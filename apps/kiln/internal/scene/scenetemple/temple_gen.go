package scenetemple

import (
	"fmt"
	"math"
	"strings"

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

// Supported procedural ancient temple architecture preset types for BuildTemple.
const (
	TempleTypeStepPyramid     = "step-pyramid"
	TempleTypeColonnade       = "colonnade"
	TempleTypeSanctumAltar    = "sanctum-altar"
	TempleTypeToriiGate       = "torii-gate"
	TempleTypePagoda          = "pagoda"
	TempleTypePylonGate       = "pylon-gate"
	TempleTypeTempleCourtyard = "temple-courtyard"
)

// Supported architectural material styles for BuildTemple.
const (
	TempleStyleSandstone   = "sandstone"
	TempleStyleMarble      = "marble"
	TempleStyleJadeStone   = "jade-stone"
	TempleStyleCrimsonWood = "crimson-wood"
	TempleStyleObsidian    = "obsidian"
)

// Defaults and limits for procedural ancient temple generation.
const (
	DefaultTempleType      = TempleTypeStepPyramid
	DefaultTempleStyle     = TempleStyleSandstone
	DefaultTempleTiers     = 4
	MinTempleTiers         = 1
	MaxTempleTiers         = 12
	DefaultTempleWeathered = 0.3
	DefaultTempleSeed      = int64(1)
)

// TempleTypes returns all 7 supported procedural ancient temple presets in canonical order.
func TempleTypes() []string {
	return []string{
		TempleTypeStepPyramid,
		TempleTypeColonnade,
		TempleTypeSanctumAltar,
		TempleTypeToriiGate,
		TempleTypePagoda,
		TempleTypePylonGate,
		TempleTypeTempleCourtyard,
	}
}

// TempleStyles returns all 5 supported temple material styles in canonical order.
func TempleStyles() []string {
	return []string{
		TempleStyleSandstone,
		TempleStyleMarble,
		TempleStyleJadeStone,
		TempleStyleCrimsonWood,
		TempleStyleObsidian,
	}
}

// TempleSpec configures procedural ancient temple, pyramid, colonnade, pagoda, and
// monument architecture generation. Generated assets rest flush on y = 0 with
// deterministic geometry, clean UVs, outward unit normals, tangents, and PBR materials.
type TempleSpec struct {
	Type              string  `json:"type,omitempty"`
	Style             string  `json:"style,omitempty"`
	Tiers             int     `json:"tiers,omitempty"`
	TiersExplicit     bool    `json:"-"`
	Weathered         float64 `json:"weathered,omitempty"`
	WeatheredExplicit bool    `json:"-"`
	Width             float64 `json:"width,omitempty"`
	Depth             float64 `json:"depth,omitempty"`
	Height            float64 `json:"height,omitempty"`
	Seed              int64   `json:"seed,omitempty"`
}

// TempleStats summarizes a generated procedural ancient temple architecture asset.
type TempleStats struct {
	Type        string         `json:"type"`
	Style       string         `json:"style"`
	Tiers       int            `json:"tiers"`
	Weathered   float64        `json:"weathered"`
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

type templDefaults struct {
	Width  float64 `json:"-" yaml:"-" xml:"-"`
	Depth  float64 `json:"-" yaml:"-" xml:"-"`
	Height float64 `json:"-" yaml:"-" xml:"-"`
}

func templDefaultDims(preset string, tiers int) (templDefaults, bool) {
	switch preset {
	case TempleTypeStepPyramid:
		h := 4.4 + float64(tiers)*1.15
		span := 8.8 + float64(tiers)*1.1
		return templDefaults{Width: span, Depth: span, Height: h}, true
	case TempleTypeColonnade:
		return templDefaults{Width: 9.6, Depth: 12.0, Height: 6.4}, true
	case TempleTypeSanctumAltar:
		return templDefaults{Width: 6.8, Depth: 6.8, Height: 3.8}, true
	case TempleTypeToriiGate:
		return templDefaults{Width: 6.4, Depth: 1.9, Height: 5.4}, true
	case TempleTypePagoda:
		h := 3.6 + float64(tiers)*2.1
		span := 5.6 + float64(min(tiers, 6))*0.35
		return templDefaults{Width: span, Depth: span, Height: h}, true
	case TempleTypePylonGate:
		return templDefaults{Width: 11.4, Depth: 3.6, Height: 7.2}, true
	case TempleTypeTempleCourtyard:
		return templDefaults{Width: 14.0, Depth: 15.0, Height: 5.8}, true
	default:
		return templDefaults{}, false
	}
}

type templStylePalette struct {
	stoneRGB      [3]float64
	accentRGB     [3]float64
	trimRGB       [3]float64
	roofRGB       [3]float64
	glowRGB       [3]float64
	emissiveRGB   [3]float64
	stoneRough    float64
	stoneMetal    float64
	accentRough   float64
	accentMetal   float64
	trimRough     float64
	trimMetal     float64
	roofRough     float64
	roofMetal     float64
	mossTintRGB   [3]float64
	weatherDarken float64
}

func templPaletteForStyle(style string) (templStylePalette, bool) {
	switch style {
	case TempleStyleSandstone:
		return templStylePalette{
			stoneRGB:      [3]float64{0.76, 0.63, 0.45},
			accentRGB:     [3]float64{0.62, 0.50, 0.35},
			trimRGB:       [3]float64{0.84, 0.66, 0.25},
			roofRGB:       [3]float64{0.34, 0.25, 0.19},
			glowRGB:       [3]float64{1.00, 0.74, 0.28},
			emissiveRGB:   [3]float64{3.6, 2.0, 0.55},
			stoneRough:    0.78,
			stoneMetal:    0.02,
			accentRough:   0.84,
			accentMetal:   0.02,
			trimRough:     0.26,
			trimMetal:     0.88,
			roofRough:     0.74,
			roofMetal:     0.06,
			mossTintRGB:   [3]float64{0.36, 0.45, 0.27},
			weatherDarken: 0.16,
		}, true
	case TempleStyleMarble:
		return templStylePalette{
			stoneRGB:      [3]float64{0.88, 0.86, 0.82},
			accentRGB:     [3]float64{0.74, 0.72, 0.68},
			trimRGB:       [3]float64{0.88, 0.72, 0.30},
			roofRGB:       [3]float64{0.32, 0.24, 0.22},
			glowRGB:       [3]float64{1.00, 0.82, 0.42},
			emissiveRGB:   [3]float64{3.4, 2.2, 0.75},
			stoneRough:    0.42,
			stoneMetal:    0.02,
			accentRough:   0.54,
			accentMetal:   0.03,
			trimRough:     0.20,
			trimMetal:     0.92,
			roofRough:     0.66,
			roofMetal:     0.05,
			mossTintRGB:   [3]float64{0.44, 0.50, 0.38},
			weatherDarken: 0.14,
		}, true
	case TempleStyleJadeStone:
		return templStylePalette{
			stoneRGB:      [3]float64{0.30, 0.52, 0.42},
			accentRGB:     [3]float64{0.22, 0.37, 0.31},
			trimRGB:       [3]float64{0.80, 0.64, 0.24},
			roofRGB:       [3]float64{0.14, 0.22, 0.20},
			glowRGB:       [3]float64{0.46, 0.98, 0.72},
			emissiveRGB:   [3]float64{1.1, 3.4, 2.1},
			stoneRough:    0.36,
			stoneMetal:    0.06,
			accentRough:   0.52,
			accentMetal:   0.04,
			trimRough:     0.24,
			trimMetal:     0.90,
			roofRough:     0.56,
			roofMetal:     0.08,
			mossTintRGB:   [3]float64{0.24, 0.42, 0.24},
			weatherDarken: 0.12,
		}, true
	case TempleStyleCrimsonWood:
		return templStylePalette{
			stoneRGB:      [3]float64{0.58, 0.14, 0.11},
			accentRGB:     [3]float64{0.46, 0.44, 0.41},
			trimRGB:       [3]float64{0.86, 0.68, 0.24},
			roofRGB:       [3]float64{0.17, 0.19, 0.23},
			glowRGB:       [3]float64{1.00, 0.76, 0.32},
			emissiveRGB:   [3]float64{3.6, 2.1, 0.65},
			stoneRough:    0.52,
			stoneMetal:    0.04,
			accentRough:   0.76,
			accentMetal:   0.02,
			trimRough:     0.24,
			trimMetal:     0.88,
			roofRough:     0.58,
			roofMetal:     0.10,
			mossTintRGB:   [3]float64{0.34, 0.36, 0.24},
			weatherDarken: 0.18,
		}, true
	case TempleStyleObsidian:
		return templStylePalette{
			stoneRGB:      [3]float64{0.11, 0.11, 0.14},
			accentRGB:     [3]float64{0.18, 0.17, 0.22},
			trimRGB:       [3]float64{0.78, 0.56, 0.22},
			roofRGB:       [3]float64{0.07, 0.07, 0.09},
			glowRGB:       [3]float64{1.00, 0.48, 0.16},
			emissiveRGB:   [3]float64{4.0, 1.4, 0.35},
			stoneRough:    0.28,
			stoneMetal:    0.16,
			accentRough:   0.46,
			accentMetal:   0.10,
			trimRough:     0.22,
			trimMetal:     0.92,
			roofRough:     0.34,
			roofMetal:     0.14,
			mossTintRGB:   [3]float64{0.20, 0.26, 0.21},
			weatherDarken: 0.10,
		}, true
	default:
		return templStylePalette{}, false
	}
}

type templResolvedSpec struct {
	preset    string
	style     string
	palette   templStylePalette
	tiers     int
	weathered float64
	width     float64
	depth     float64
	height    float64
	defDims   templDefaults
	seed      int64
}

func templResolveSpec(spec TempleSpec) (templResolvedSpec, error) {
	preset := strings.ToLower(strings.TrimSpace(spec.Type))
	if preset == "" {
		preset = DefaultTempleType
	}
	validPreset := false
	for _, p := range TempleTypes() {
		if preset == p {
			validPreset = true
			break
		}
	}
	if !validPreset {
		return templResolvedSpec{}, fmt.Errorf("scene: unsupported temple type %q (want one of: %s)", spec.Type, strings.Join(TempleTypes(), ", "))
	}

	style := strings.ToLower(strings.TrimSpace(spec.Style))
	if style == "" {
		style = DefaultTempleStyle
	}
	palette, ok := templPaletteForStyle(style)
	if !ok {
		return templResolvedSpec{}, fmt.Errorf("scene: unsupported temple style %q (want one of: %s)", spec.Style, strings.Join(TempleStyles(), ", "))
	}

	tiers := spec.Tiers
	if !spec.TiersExplicit && tiers == 0 {
		tiers = DefaultTempleTiers
	}
	if tiers < MinTempleTiers || tiers > MaxTempleTiers {
		return templResolvedSpec{}, fmt.Errorf("scene: temple tiers must be between %d and %d, got %d", MinTempleTiers, MaxTempleTiers, tiers)
	}

	weathered := spec.Weathered
	if !spec.WeatheredExplicit && weathered == 0 {
		weathered = DefaultTempleWeathered
	}
	if math.IsNaN(weathered) || math.IsInf(weathered, 0) || weathered < 0 || weathered > 1 {
		return templResolvedSpec{}, fmt.Errorf("scene: temple weathered must be in [0, 1], got %v", spec.Weathered)
	}

	defs, _ := templDefaultDims(preset, tiers)

	w := spec.Width
	if w == 0 {
		w = defs.Width
	} else if !templIsPosFinite(w) {
		return templResolvedSpec{}, fmt.Errorf("scene: temple width must be positive, got %v", spec.Width)
	}

	d := spec.Depth
	if d == 0 {
		d = defs.Depth
	} else if !templIsPosFinite(d) {
		return templResolvedSpec{}, fmt.Errorf("scene: temple depth must be positive, got %v", spec.Depth)
	}

	h := spec.Height
	if h == 0 {
		h = defs.Height
	} else if !templIsPosFinite(h) {
		return templResolvedSpec{}, fmt.Errorf("scene: temple height must be positive, got %v", spec.Height)
	}

	seed := spec.Seed
	if seed == 0 {
		seed = DefaultTempleSeed
	}

	return templResolvedSpec{
		preset:    preset,
		style:     style,
		palette:   palette,
		tiers:     tiers,
		weathered: weathered,
		width:     w,
		depth:     d,
		height:    h,
		defDims:   defs,
		seed:      seed,
	}, nil
}

func templIsPosFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

// templRNG is a deterministic xorshift64* PRNG for temple generation.
type templRNG struct {
	state uint64
}

func templNewRNG(seed int64) *templRNG {
	s := uint64(seed) ^ 0x54454d504c454b49
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	r := &templRNG{state: s}
	r.NextU64()
	r.NextU64()
	return r
}

func (r *templRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *templRNG) Unit() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *templRNG) RangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.Unit()
}

func (r *templRNG) Signed(amp float64) float64 {
	return (r.Unit()*2.0 - 1.0) * amp
}

// templMeshBuilder accumulates geometry for a single PBR material slot.
type templMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

type templBuilderSet struct {
	stone  templMeshBuilder
	accent templMeshBuilder
	trim   templMeshBuilder
	roof   templMeshBuilder
	glow   templMeshBuilder
}

func templVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func templVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func templVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func templVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func templVecNorm(a [3]float64) [3]float64 {
	l := templVecLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func templRotEuler(p [3]float64, rx, ry, rz float64) [3]float64 {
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

func templClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func templLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func templToVec3(p [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])}
}

func (b *templMeshBuilder) AddTri(a, c, d [3]float64, uvA, uvC, uvD [2]float64) {
	cr := templVecCross(templVecSub(c, a), templVecSub(d, a))
	if templVecLen(cr) < 1e-12 {
		return
	}
	n := templVecNorm(cr)
	base := uint32(len(b.Pos))
	nv := templToVec3(n)
	b.Pos = append(b.Pos, templToVec3(a), templToVec3(c), templToVec3(d))
	b.Nrm = append(b.Nrm, nv, nv, nv)
	b.Uv = append(b.Uv,
		math3d.Vec2{X: float32(uvA[0]), Y: float32(uvA[1])},
		math3d.Vec2{X: float32(uvC[0]), Y: float32(uvC[1])},
		math3d.Vec2{X: float32(uvD[0]), Y: float32(uvD[1])},
	)
	b.Idx = append(b.Idx, base, base+1, base+2)
}

func (b *templMeshBuilder) AddQuad(p0, p1, p2, p3 [3]float64, uScale, vScale float64) {
	b.AddTri(p0, p1, p2, [2]float64{0, 0}, [2]float64{uScale, 0}, [2]float64{uScale, vScale})
	b.AddTri(p0, p2, p3, [2]float64{0, 0}, [2]float64{uScale, vScale}, [2]float64{0, vScale})
}

func (b *templMeshBuilder) AddBox(x0, y0, z0, x1, y1, z1 float64) {
	if x0 > x1 {
		x0, x1 = x1, x0
	}
	if y0 > y1 {
		y0, y1 = y1, y0
	}
	if z0 > z1 {
		z0, z1 = z1, z0
	}
	b.AddOrientedBox(
		[3]float64{0.5 * (x0 + x1), 0.5 * (y0 + y1), 0.5 * (z0 + z1)},
		x1-x0, y1-y0, z1-z0,
		0, 0, 0,
	)
}

func (b *templMeshBuilder) AddOrientedBox(center [3]float64, sx, sy, sz, rx, ry, rz float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	local := [8][3]float64{
		{-hx, -hy, -hz}, // 0
		{hx, -hy, -hz},  // 1
		{hx, hy, -hz},   // 2
		{-hx, hy, -hz},  // 3
		{-hx, -hy, hz},  // 4
		{hx, -hy, hz},   // 5
		{hx, hy, hz},    // 6
		{-hx, hy, hz},   // 7
	}
	var pts [8][3]float64
	for i, lp := range local {
		pts[i] = templVecAdd(center, templRotEuler(lp, rx, ry, rz))
	}
	// +Z front, -Z back, +X right, -X left, +Y top, -Y bottom (CCW outward)
	b.AddQuad(pts[4], pts[5], pts[6], pts[7], sx, sy)
	b.AddQuad(pts[1], pts[0], pts[3], pts[2], sx, sy)
	b.AddQuad(pts[5], pts[1], pts[2], pts[6], sz, sy)
	b.AddQuad(pts[0], pts[4], pts[7], pts[3], sz, sy)
	b.AddQuad(pts[7], pts[6], pts[2], pts[3], sx, sz)
	b.AddQuad(pts[0], pts[1], pts[5], pts[4], sx, sz)
}

// addTaperedBox adds a frustum centered at (cx, cz) from y0 to y1 with bottom (bw, bd) and top (tw, td).
func (b *templMeshBuilder) AddTaperedBox(cx, cz, y0, y1, bw, bd, tw, td float64) {
	if y1-y0 <= 1e-6 {
		return
	}
	hbw, hbd := bw*0.5, bd*0.5
	htw, htd := tw*0.5, td*0.5
	p0 := [3]float64{cx - hbw, y0, cz - hbd}
	p1 := [3]float64{cx + hbw, y0, cz - hbd}
	p2 := [3]float64{cx + hbw, y0, cz + hbd}
	p3 := [3]float64{cx - hbw, y0, cz + hbd}
	p4 := [3]float64{cx - htw, y1, cz - htd}
	p5 := [3]float64{cx + htw, y1, cz - htd}
	p6 := [3]float64{cx + htw, y1, cz + htd}
	p7 := [3]float64{cx - htw, y1, cz + htd}

	dy := y1 - y0
	avgW := 0.5 * (bw + tw)
	avgD := 0.5 * (bd + td)
	// +Z, -Z, +X, -X, +Y, -Y (all CCW outward)
	b.AddQuad(p3, p2, p6, p7, avgW, dy)
	b.AddQuad(p1, p0, p4, p5, avgW, dy)
	b.AddQuad(p2, p1, p5, p6, avgD, dy)
	b.AddQuad(p0, p3, p7, p4, avgD, dy)
	if tw > 1e-6 && td > 1e-6 {
		b.AddQuad(p7, p6, p5, p4, tw, td)
	}
	if bw > 1e-6 && bd > 1e-6 {
		b.AddQuad(p0, p1, p2, p3, bw, bd)
	}
}

// addCylinder adds a vertical cylinder/frustum centered at (cx, cz) from y0 to y1.
func (b *templMeshBuilder) AddCylinder(cx, cz, y0, y1, rBot, rTop float64, segs int) {
	if y1-y0 <= 1e-6 || segs < 3 {
		return
	}
	dy := y1 - y0
	botC := [3]float64{cx, y0, cz}
	topC := [3]float64{cx, y1, cz}
	for i := 0; i < segs; i++ {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		b0 := [3]float64{cx + rBot*c0, y0, cz + rBot*s0}
		b1 := [3]float64{cx + rBot*c1, y0, cz + rBot*s1}
		t0 := [3]float64{cx + rTop*c0, y1, cz + rTop*s0}
		t1 := [3]float64{cx + rTop*c1, y1, cz + rTop*s1}

		arc := (2.0 * math.Pi * 0.5 * (rBot + rTop)) / float64(segs)
		// Outward CCW side wall
		if rTop > 1e-6 && rBot > 1e-6 {
			b.AddQuad(b0, t0, t1, b1, dy, arc)
		} else if rTop <= 1e-6 && rBot > 1e-6 {
			b.AddTri(b0, topC, b1, [2]float64{0, 0}, [2]float64{0.5 * arc, dy}, [2]float64{arc, 0})
		} else if rBot <= 1e-6 && rTop > 1e-6 {
			b.AddTri(botC, t0, t1, [2]float64{0.5 * arc, 0}, [2]float64{0, dy}, [2]float64{arc, dy})
		}
		if rTop > 1e-6 {
			b.AddTri(topC, t1, t0, [2]float64{0.5, 0.5}, [2]float64{0.5 + 0.5*c1, 0.5 + 0.5*s1}, [2]float64{0.5 + 0.5*c0, 0.5 + 0.5*s0})
		}
		if rBot > 1e-6 {
			b.AddTri(botC, b0, b1, [2]float64{0.5, 0.5}, [2]float64{0.5 + 0.5*c0, 0.5 + 0.5*s0}, [2]float64{0.5 + 0.5*c1, 0.5 + 0.5*s1})
		}
	}
}

// addFlutedColumn adds a classical fluted cylindrical shaft with entasis taper and flutes.
func (b *templMeshBuilder) AddFlutedColumn(cx, cz, y0, y1, rBot, rTop float64, flutes int) {
	if y1-y0 <= 1e-6 || flutes < 4 {
		return
	}
	segs := flutes * 2
	rings := 4
	dy := y1 - y0
	fluteDepth := 0.075 * rBot

	ringPt := func(ring, seg int) [3]float64 {
		t := float64(ring) / float64(rings)
		y := templLerp(y0, y1, t)
		// Subtle classical entasis bulge around t = 0.35.
		entasis := 1.0 + 0.025*math.Sin(t*math.Pi)
		baseR := templLerp(rBot, rTop, t) * entasis
		if seg%2 == 1 {
			baseR -= fluteDepth * math.Sin(templClamp(t, 0.06, 0.94)*math.Pi)
		}
		a := 2.0 * math.Pi * float64(seg) / float64(segs)
		return [3]float64{cx + baseR*math.Cos(a), y, cz + baseR*math.Sin(a)}
	}

	for r := 0; r < rings; r++ {
		segH := dy / float64(rings)
		for i := 0; i < segs; i++ {
			b0 := ringPt(r, i)
			b1 := ringPt(r, (i+1)%segs)
			t0 := ringPt(r+1, i)
			t1 := ringPt(r+1, (i+1)%segs)
			arc := (2.0 * math.Pi * rBot) / float64(segs)
			b.AddQuad(b0, t0, t1, b1, segH, arc)
		}
	}

	// Top and bottom caps.
	botC := [3]float64{cx, y0, cz}
	topC := [3]float64{cx, y1, cz}
	for i := 0; i < segs; i++ {
		b0 := ringPt(0, i)
		b1 := ringPt(0, (i+1)%segs)
		t0 := ringPt(rings, i)
		t1 := ringPt(rings, (i+1)%segs)
		b.AddTri(topC, t1, t0, [2]float64{0.5, 0.5}, [2]float64{1, 0.5}, [2]float64{0.5, 1})
		b.AddTri(botC, b0, b1, [2]float64{0.5, 0.5}, [2]float64{1, 0.5}, [2]float64{0.5, 1})
	}
}

// addCylinderBetween adds a cylinder/frustum connecting p0 to p1.
func (b *templMeshBuilder) AddCylinderBetween(p0, p1 [3]float64, r0, r1 float64, segs int) {
	axis := templVecSub(p1, p0)
	length := templVecLen(axis)
	if length <= 1e-6 || segs < 3 {
		return
	}
	dir := templVecNorm(axis)
	up := [3]float64{0, 1, 0}
	if math.Abs(dir[1]) > 0.95 {
		up = [3]float64{1, 0, 0}
	}
	u := templVecNorm(templVecCross(up, dir))
	v := templVecNorm(templVecCross(dir, u))

	pt := func(base [3]float64, r, a float64) [3]float64 {
		ca, sa := math.Cos(a), math.Sin(a)
		return [3]float64{
			base[0] + r*(u[0]*ca+v[0]*sa),
			base[1] + r*(u[1]*ca+v[1]*sa),
			base[2] + r*(u[2]*ca+v[2]*sa),
		}
	}

	for i := 0; i < segs; i++ {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		b0 := pt(p0, r0, a0)
		b1 := pt(p0, r0, a1)
		t0 := pt(p1, r1, a0)
		t1 := pt(p1, r1, a1)
		arc := (2.0 * math.Pi * 0.5 * (r0 + r1)) / float64(segs)
		// (u, v, dir) is right-handed: u x v = dir, so b0->b1->t1->t0 points outward!
		b.AddQuad(b0, b1, t1, t0, arc, length)
		if r1 > 1e-6 {
			b.AddTri(p1, t0, t1, [2]float64{0.5, 0.5}, [2]float64{1, 0.5}, [2]float64{0.5, 1})
		}
		if r0 > 1e-6 {
			b.AddTri(p0, b1, b0, [2]float64{0.5, 0.5}, [2]float64{1, 0.5}, [2]float64{0.5, 1})
		}
	}
}

// addTriangularPrismZ adds a symmetric gable/pediment prism extruded along Z from z0 to z1.
func (b *templMeshBuilder) addTriangularPrismZ(cx, yBase, apexH, baseW, z0, z1 float64) {
	if baseW <= 1e-6 || apexH <= 1e-6 || z1-z0 <= 1e-6 {
		return
	}
	hw := baseW * 0.5
	depth := z1 - z0
	slope := math.Hypot(hw, apexH)
	// Front (+Z) triangle
	fL := [3]float64{cx - hw, yBase, z1}
	fR := [3]float64{cx + hw, yBase, z1}
	fA := [3]float64{cx, yBase + apexH, z1}
	// Back (-Z) triangle
	bL := [3]float64{cx - hw, yBase, z0}
	bR := [3]float64{cx + hw, yBase, z0}
	bA := [3]float64{cx, yBase + apexH, z0}

	// Front +Z, Back -Z
	b.AddTri(fL, fR, fA, [2]float64{0, 0}, [2]float64{baseW, 0}, [2]float64{hw, apexH})
	b.AddTri(bR, bL, bA, [2]float64{0, 0}, [2]float64{baseW, 0}, [2]float64{hw, apexH})
	// Right slope, Left slope, Bottom
	b.AddQuad(fR, bR, bA, fA, depth, slope)
	b.AddQuad(bL, fL, fA, bA, depth, slope)
	b.AddQuad(bL, bR, fR, fL, baseW, depth)
}

// addPagodaRoofTier adds a sweeping square pagoda roof with upturned curved eaves.
func (b *templMeshBuilder) addPagodaRoofTier(cx, cz, yEave, yPeak, outerW, innerW, eaveLift float64) {
	if outerW <= innerW+1e-4 || yPeak <= yEave+1e-4 {
		return
	}
	steps := 5
	thickness := max(0.08, (yPeak-yEave)*0.12)

	ringHalf := func(s int) (half, y float64) {
		t := float64(s) / float64(steps)
		// Concave swoop: steep near top, flattening and lifting at outer eave.
		half = templLerp(outerW*0.5, innerW*0.5, t)
		curveY := math.Pow(t, 1.55)
		lift := eaveLift * math.Pow(1.0-t, 2.2)
		y = templLerp(yEave, yPeak, curveY) + lift
		return half, y
	}

	// Corner flare adds upturned pagoda wing tips at the 4 corners.
	cornerPt := func(s, corner int, yOff float64) [3]float64 {
		t := float64(s) / float64(steps)
		half, y := ringHalf(s)
		tipLift := eaveLift * 1.45 * math.Pow(1.0-t, 2.6)
		tipOut := 1.0 + 0.06*math.Pow(1.0-t, 2.0)
		h := half * tipOut
		switch corner {
		case 0:
			return [3]float64{cx - h, y + tipLift + yOff, cz - h}
		case 1:
			return [3]float64{cx + h, y + tipLift + yOff, cz - h}
		case 2:
			return [3]float64{cx + h, y + tipLift + yOff, cz + h}
		default:
			return [3]float64{cx - h, y + tipLift + yOff, cz + h}
		}
	}

	// Midpoint along each edge (no corner tip lift) creates authentic concave upward corners.
	midPt := func(s, side int, yOff float64) [3]float64 {
		half, y := ringHalf(s)
		switch side {
		case 0: // -Z
			return [3]float64{cx, y + yOff, cz - half}
		case 1: // +X
			return [3]float64{cx + half, y + yOff, cz}
		case 2: // +Z
			return [3]float64{cx, y + yOff, cz + half}
		default: // -X
			return [3]float64{cx - half, y + yOff, cz}
		}
	}

	for s := 0; s < steps; s++ {
		for side := 0; side < 4; side++ {
			cA := side
			cB := (side + 1) % 4

			// Upper roof surface (2 quads per side: cA -> mid -> cB)
			oA := cornerPt(s, cA, 0)
			oM := midPt(s, side, 0)
			oB := cornerPt(s, cB, 0)
			iA := cornerPt(s+1, cA, 0)
			iM := midPt(s+1, side, 0)
			iB := cornerPt(s+1, cB, 0)

			// Outward-upward CCW
			b.AddQuad(oB, oM, iM, iB, 1.0, 0.5)
			b.AddQuad(oM, oA, iA, iM, 1.0, 0.5)

			// Lower soffit surface (outward-downward CCW)
			loA := cornerPt(s, cA, -thickness)
			loM := midPt(s, side, -thickness)
			loB := cornerPt(s, cB, -thickness)
			liA := cornerPt(s+1, cA, -thickness)
			liM := midPt(s+1, side, -thickness)
			liB := cornerPt(s+1, cB, -thickness)

			b.AddQuad(loM, loB, liB, liM, 1.0, 0.5)
			b.AddQuad(loA, loM, liM, liA, 1.0, 0.5)

			// Outer eave fascia rim at s == 0
			if s == 0 {
				b.AddQuad(loB, loM, oM, oB, 1.0, thickness)
				b.AddQuad(loM, loA, oA, oM, 1.0, thickness)
			}
		}
	}
}

// addFlame adds a stylized multi-faceted brazier flame / glowing relic core at (cx, yBase, cz).
func (b *templMeshBuilder) addFlame(cx, yBase, cz, radius, height float64) {
	if radius <= 1e-5 || height <= 1e-5 {
		return
	}
	midY := yBase + height*0.38
	b.AddCylinder(cx, cz, yBase, midY, radius*0.55, radius, 8)
	b.AddCylinder(cx, cz, midY, yBase+height, radius, 0, 8)
}

func (b *templMeshBuilder) ScaleShift(sx, sy, sz, dy float64) {
	invX, invY, invZ := 1.0/sx, 1.0/sy, 1.0/sz
	for i := range b.Pos {
		b.Pos[i] = math3d.Vec3{
			X: float32(float64(b.Pos[i].X) * sx),
			Y: float32(float64(b.Pos[i].Y)*sy + dy),
			Z: float32(float64(b.Pos[i].Z) * sz),
		}
		n := templVecNorm([3]float64{
			float64(b.Nrm[i].X) * invX,
			float64(b.Nrm[i].Y) * invY,
			float64(b.Nrm[i].Z) * invZ,
		})
		b.Nrm[i] = templToVec3(n)
	}
}

func (b *templMeshBuilder) InternalAppendFrom(src *templMeshBuilder, offset [3]float64, rx, ry, rz, scale float64) {
	if len(src.Pos) == 0 || len(src.Idx) == 0 {
		return
	}
	base := uint32(len(b.Pos))
	for i := range src.Pos {
		p := [3]float64{float64(src.Pos[i].X) * scale, float64(src.Pos[i].Y) * scale, float64(src.Pos[i].Z) * scale}
		p = templVecAdd(templRotEuler(p, rx, ry, rz), offset)
		b.Pos = append(b.Pos, templToVec3(p))

		n := [3]float64{float64(src.Nrm[i].X), float64(src.Nrm[i].Y), float64(src.Nrm[i].Z)}
		n = templVecNorm(templRotEuler(n, rx, ry, rz))
		b.Nrm = append(b.Nrm, templToVec3(n))
		b.Uv = append(b.Uv, src.Uv[i])
	}
	for _, idx := range src.Idx {
		b.Idx = append(b.Idx, base+idx)
	}
}

func templAppendSet(dst, src *templBuilderSet, offset [3]float64, rx, ry, rz, scale float64) {
	dst.stone.InternalAppendFrom(&src.stone, offset, rx, ry, rz, scale)
	dst.accent.InternalAppendFrom(&src.accent, offset, rx, ry, rz, scale)
	dst.trim.InternalAppendFrom(&src.trim, offset, rx, ry, rz, scale)
	dst.roof.InternalAppendFrom(&src.roof, offset, rx, ry, rz, scale)
	dst.glow.InternalAppendFrom(&src.glow, offset, rx, ry, rz, scale)
}

func templSetBoundsY(bs *templBuilderSet) (float64, float64) {
	minY := math.Inf(1)
	maxY := math.Inf(-1)
	for _, b := range []*templMeshBuilder{&bs.stone, &bs.accent, &bs.trim, &bs.roof, &bs.glow} {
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

// BuildTemple generates a deterministic procedural ancient temple, pyramid, colonnade,
// sanctum altar, torii gate, pagoda, pylon gate, or temple courtyard aligned flush to
// y = 0 with clean UVs, outward unit normals, tangents, and distinct PBR materials.
func BuildTemple(spec TempleSpec) (*sceneclothedit1.Scene, TempleStats, error) {
	norm, err := templResolveSpec(spec)
	if err != nil {
		return nil, TempleStats{}, err
	}

	rng := templNewRNG(norm.seed)
	var bs templBuilderSet

	switch norm.preset {
	case TempleTypeStepPyramid:
		templBuildStepPyramid(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, norm.tiers, norm.weathered, rng)
	case TempleTypeColonnade:
		templBuildColonnade(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, norm.weathered, rng)
	case TempleTypeSanctumAltar:
		templBuildSanctumAltar(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, norm.weathered, rng)
	case TempleTypeToriiGate:
		templBuildToriiGate(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, norm.weathered, rng)
	case TempleTypePagoda:
		templBuildPagoda(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, norm.tiers, norm.weathered, rng)
	case TempleTypePylonGate:
		templBuildPylonGate(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, norm.weathered, rng)
	case TempleTypeTempleCourtyard:
		templBuildCourtyard(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, norm.weathered, rng)
	}

	sx := norm.width / norm.defDims.Width
	sy := norm.height / norm.defDims.Height
	sz := norm.depth / norm.defDims.Depth

	minY, _ := templSetBoundsY(&bs)
	dy := 0.0
	if !math.IsInf(minY, 0) {
		dy = -minY * sy
	}

	for _, b := range []*templMeshBuilder{&bs.stone, &bs.accent, &bs.trim, &bs.roof, &bs.glow} {
		b.ScaleShift(sx, sy, sz, dy)
	}

	// Build weathered style-specific PBR material slots.
	p := norm.palette
	w := norm.weathered
	blendWeather := func(base [3]float64, mossWeight float64) math3d.Vec4 {
		darken := 1.0 - p.weatherDarken*w
		t := templClamp(w*mossWeight, 0, 0.65)
		return math3d.Vec4{
			X: float32(templClamp(templLerp(base[0]*darken, p.mossTintRGB[0], t), 0.02, 1.0)),
			Y: float32(templClamp(templLerp(base[1]*darken, p.mossTintRGB[1], t), 0.02, 1.0)),
			Z: float32(templClamp(templLerp(base[2]*darken, p.mossTintRGB[2], t), 0.02, 1.0)),
			W: 1.0,
		}
	}

	type templSlot struct {
		name      string
		builder   *templMeshBuilder
		color     math3d.Vec4
		roughness float32
		metallic  float32
		emissive  math3d.Vec3
	}

	slots := []templSlot{
		{
			name:      "carved_stone",
			builder:   &bs.stone,
			color:     blendWeather(p.stoneRGB, 0.28),
			roughness: float32(templClamp(p.stoneRough+0.20*w, 0.20, 0.98)),
			metallic:  float32(templClamp(p.stoneMetal*(1.0-0.4*w), 0.0, 0.95)),
		},
		{
			name:      "accent_stone",
			builder:   &bs.accent,
			color:     blendWeather(p.accentRGB, 0.45),
			roughness: float32(templClamp(p.accentRough+0.18*w, 0.25, 0.98)),
			metallic:  float32(templClamp(p.accentMetal*(1.0-0.4*w), 0.0, 0.95)),
		},
		{
			name:      "gold_trim",
			builder:   &bs.trim,
			color:     blendWeather(p.trimRGB, 0.14),
			roughness: float32(templClamp(p.trimRough+0.26*w, 0.14, 0.80)),
			metallic:  float32(templClamp(p.trimMetal-0.22*w, 0.45, 0.96)),
		},
		{
			name:      "roof_tile",
			builder:   &bs.roof,
			color:     blendWeather(p.roofRGB, 0.22),
			roughness: float32(templClamp(p.roofRough+0.18*w, 0.24, 0.96)),
			metallic:  float32(templClamp(p.roofMetal*(1.0-0.3*w), 0.0, 0.85)),
		},
		{
			name:      "brazier_glow",
			builder:   &bs.glow,
			color:     math3d.Vec4{X: float32(p.glowRGB[0]), Y: float32(p.glowRGB[1]), Z: float32(p.glowRGB[2]), W: 1.0},
			roughness: 0.16,
			metallic:  0.02,
			emissive:  math3d.Vec3{X: float32(p.emissiveRGB[0]), Y: float32(p.emissiveRGB[1]), Z: float32(p.emissiveRGB[2])},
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
			Indices:   sl.builder.Idx,
		})
		if len(mesh.UVs) != len(mesh.Positions) {
			hasUVs = false
		}
		if err := sceneuvpack.RegeneratePartTangents(&mesh); err != nil {
			return nil, TempleStats{}, fmt.Errorf("scene: temple %s %s tangents: %w", norm.preset, sl.name, err)
		}
		if len(mesh.Tangents) != len(mesh.Positions) {
			hasTangents = false
		}
		for _, pt := range mesh.Positions {
			bounds.Min[0] = min(bounds.Min[0], float64(pt.X))
			bounds.Min[1] = min(bounds.Min[1], float64(pt.Y))
			bounds.Min[2] = min(bounds.Min[2], float64(pt.Z))
			bounds.Max[0] = max(bounds.Max[0], float64(pt.X))
			bounds.Max[1] = max(bounds.Max[1], float64(pt.Y))
			bounds.Max[2] = max(bounds.Max[2], float64(pt.Z))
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
		return nil, TempleStats{}, fmt.Errorf("scene: temple %q produced no geometry", norm.preset)
	}

	nodeName := "temple_" + strings.ReplaceAll(norm.preset, "-", "_")
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, TempleStats{}, err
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
	stats := TempleStats{
		Type:        norm.preset,
		Style:       norm.style,
		Tiers:       norm.tiers,
		Weathered:   scenescatter.Round6(norm.weathered),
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

// templAddBrazier places a carved pedestal brazier with bronze bowl and glowing flame at (cx, yBase, cz).
func templAddBrazier(bs *templBuilderSet, cx, yBase, cz, scale float64) {
	plinthH := 0.16 * scale
	shaftH := 0.56 * scale
	bowlY := yBase + plinthH + shaftH
	bowlH := 0.24 * scale

	bs.accent.AddTaperedBox(cx, cz, yBase, yBase+plinthH, 0.54*scale, 0.54*scale, 0.44*scale, 0.44*scale)
	bs.stone.AddCylinder(cx, cz, yBase+plinthH, bowlY, 0.16*scale, 0.13*scale, 8)
	bs.trim.AddCylinder(cx, cz, bowlY-0.04*scale, bowlY+0.04*scale, 0.18*scale, 0.22*scale, 10)
	bs.trim.AddCylinder(cx, cz, bowlY, bowlY+bowlH, 0.18*scale, 0.34*scale, 10)
	bs.roof.AddCylinder(cx, cz, bowlY+bowlH*0.72, bowlY+bowlH*0.92, 0.25*scale, 0.27*scale, 10)
	bs.glow.addFlame(cx, bowlY+bowlH*0.86, cz, 0.19*scale, 0.44*scale)
}

// templAddClassicalColumn places a fluted classical column with Attic base, shaft, collar, and capital.
func templAddClassicalColumn(bs *templBuilderSet, cx, cz, yBase, totalH, radius float64, flutes int) {
	plinthH := totalH * 0.06
	torusH := totalH * 0.04
	capH := totalH * 0.08
	abacusH := totalH * 0.05
	shaftY0 := yBase + plinthH + torusH
	shaftY1 := yBase + totalH - capH - abacusH

	// Stepped square plinth + molded torus base.
	bs.accent.AddBox(cx-radius*1.42, yBase, cz-radius*1.42, cx+radius*1.42, yBase+plinthH, cz+radius*1.42)
	bs.stone.AddCylinder(cx, cz, yBase+plinthH, shaftY0, radius*1.24, radius*1.06, 12)

	// Fluted shaft with slight taper.
	bs.stone.AddFlutedColumn(cx, cz, shaftY0, shaftY1, radius, radius*0.86, flutes)

	// Gold necking ring + flared echinus + square abacus.
	bs.trim.AddCylinder(cx, cz, shaftY1-totalH*0.018, shaftY1+totalH*0.012, radius*0.92, radius*0.95, 12)
	bs.stone.AddCylinder(cx, cz, shaftY1, shaftY1+capH, radius*0.88, radius*1.32, 12)
	bs.accent.AddBox(cx-radius*1.40, shaftY1+capH, cz-radius*1.40, cx+radius*1.40, yBase+totalH, cz+radius*1.40)
}

// 1. Step-Pyramid: Mesoamerican / Mayan terraced stepped stone pyramid with grand staircase,
// flanking balustrades, and flat-roofed summit sanctuary temple.
func templBuildStepPyramid(bs *templBuilderSet, w, d, h float64, tiers int, weathered float64, rng *templRNG) {
	pyramidH := h * 0.72
	sanctuaryH := h - pyramidH
	tierH := pyramidH / float64(tiers)
	topFrac := 0.34

	// Broad foundation apron flush on y = 0.
	apronH := min(0.24, tierH*0.22)
	bs.accent.AddTaperedBox(0, 0, 0, apronH, w*1.02, d*1.02, w*0.99, d*0.99)

	// Stepped battered terraces.
	curY := apronH
	effTierH := (pyramidH - apronH) / float64(tiers)
	for i := 0; i < tiers; i++ {
		t0 := float64(i) / float64(tiers)
		t1 := float64(i+1) / float64(tiers)
		bw := templLerp(w*0.98, w*topFrac, t0)
		bd := templLerp(d*0.98, d*topFrac, t0)
		tw := bw * 0.94
		td := bd * 0.94

		jitter := rng.Signed(0.015 * weathered * bw)
		bs.stone.AddTaperedBox(jitter*0.2, 0, curY, curY+effTierH*0.86, bw, bd, tw, td)
		// Recessed cornice band capping each terrace.
		bs.accent.AddTaperedBox(jitter*0.2, 0, curY+effTierH*0.86, curY+effTierH, tw*1.025, td*1.025, tw*0.995, td*0.995)

		// Subtle bronze/gold relief band on alternating terraces.
		if i%2 == 1 || i == tiers-1 {
			bandY0 := curY + effTierH*0.76
			bandY1 := curY + effTierH*0.84
			bs.trim.AddBox(-tw*0.505, bandY0, -td*0.505, tw*0.505, bandY1, td*0.505)
		}

		// Corner weathered stone blocks.
		if weathered > 0.15 {
			for _, sx := range []float64{-1, 1} {
				for _, sz := range []float64{-1, 1} {
					if rng.Unit() < 0.45+0.35*weathered {
						bx := sx * (tw*0.48 - 0.18)
						bz := sz * (td*0.48 - 0.18)
						bs.accent.AddBox(bx-0.16, curY+effTierH, bz-0.16, bx+0.16, curY+effTierH+0.10, bz+0.16)
					}
				}
			}
		}

		_ = t1
		curY += effTierH
	}

	// Grand central staircase along +Z face from ground to summit platform.
	stairW := w * 0.24
	zBot := d * 0.52
	zTop := d * topFrac * 0.48
	numSteps := max(10, tiers*4)
	stepRise := pyramidH / float64(numSteps)
	stepRun := (zBot - zTop) / float64(numSteps)

	for s := 0; s < numSteps; s++ {
		y0 := float64(s) * stepRise
		y1 := y0 + stepRise
		zFront := zBot - float64(s)*stepRun
		zBack := zFront - stepRun*1.25
		bs.accent.AddBox(-stairW*0.5, y0, zBack, stairW*0.5, y1, zFront)
		// Solid stair ramp core underneath.
		if s > 0 {
			bs.stone.AddBox(-stairW*0.48, 0, zBack, stairW*0.48, y0, zFront-stepRun*0.4)
		}
	}

	// Flanking sloped balustrades (alfardas) with carved terminal blocks.
	balW := stairW * 0.16
	balSlopeLen := math.Hypot(zBot-zTop, pyramidH)
	balAngle := math.Atan2(pyramidH, zBot-zTop)
	for _, side := range []float64{-1, 1} {
		bx := side * (stairW*0.5 + balW*0.5)
		midY := pyramidH * 0.5
		midZ := 0.5 * (zBot + zTop)
		bs.stone.AddOrientedBox([3]float64{bx, midY + 0.16, midZ}, balW, 0.38, balSlopeLen*1.02, balAngle, 0, 0)
		// Lower carved serpent-head pedestal at stair foot.
		bs.accent.AddTaperedBox(bx, zBot+0.18, 0, 0.62, balW*1.35, 0.62, balW*1.15, 0.52)
		bs.trim.AddBox(bx-balW*0.45, 0.42, zBot-0.02, bx+balW*0.45, 0.52, zBot+0.44)
		// Upper balustrade finial block.
		bs.accent.AddBox(bx-balW*0.62, pyramidH, zTop-0.25, bx+balW*0.62, pyramidH+0.46, zTop+0.25)
	}

	// Summit flat-roofed sanctuary temple.
	topW := w * topFrac * 0.90
	topD := d * topFrac * 0.90
	sancW := topW * 0.78
	sancD := topD * 0.74
	wallT := max(0.24, sancW*0.14)
	doorW := sancW * 0.34
	doorH := sanctuaryH * 0.56
	roofY := pyramidH + sanctuaryH*0.72

	// Sanctuary podium threshold.
	bs.accent.AddBox(-sancW*0.56, pyramidH, -sancD*0.56, sancW*0.56, pyramidH+0.16, sancD*0.56)
	wallBase := pyramidH + 0.16

	// Back, left, and right sanctuary walls.
	bs.stone.AddBox(-sancW*0.5, wallBase, -sancD*0.5, sancW*0.5, roofY, -sancD*0.5+wallT)
	bs.stone.AddBox(-sancW*0.5, wallBase, -sancD*0.5+wallT, -sancW*0.5+wallT, roofY, sancD*0.5)
	bs.stone.AddBox(sancW*0.5-wallT, wallBase, -sancD*0.5+wallT, sancW*0.5, roofY, sancD*0.5)
	// Front portal jambs & header.
	bs.stone.AddBox(-sancW*0.5, wallBase, sancD*0.5-wallT, -doorW*0.5, roofY, sancD*0.5)
	bs.stone.AddBox(doorW*0.5, wallBase, sancD*0.5-wallT, sancW*0.5, roofY, sancD*0.5)
	bs.stone.AddBox(-doorW*0.5, wallBase+doorH, sancD*0.5-wallT, doorW*0.5, roofY, sancD*0.5)
	// Carved gold lintel above portal.
	bs.trim.AddBox(-doorW*0.66, wallBase+doorH-0.06, sancD*0.5-wallT*0.4, doorW*0.66, wallBase+doorH+0.12, sancD*0.5+0.08)

	// Projecting stepped roof frieze + flat roof slab + roof comb (cresteria).
	bs.roof.AddTaperedBox(0, 0, roofY, roofY+sanctuaryH*0.16, sancW*1.08, sancD*1.08, sancW*1.14, sancD*1.14)
	bs.trim.AddBox(-sancW*0.56, roofY+sanctuaryH*0.05, -sancD*0.56, sancW*0.56, roofY+sanctuaryH*0.10, sancD*0.56)
	combBase := roofY + sanctuaryH*0.16
	bs.stone.AddTaperedBox(0, -sancD*0.08, combBase, h, sancW*0.72, sancD*0.22, sancW*0.56, sancD*0.14)

	// Glowing inner sanctuary fire altar visible through portal.
	bs.accent.AddBox(-0.34, wallBase, -0.22, 0.34, wallBase+0.42, 0.22)
	bs.trim.AddCylinder(0, 0, wallBase+0.42, wallBase+0.56, 0.16, 0.24, 8)
	bs.glow.addFlame(0, wallBase+0.52, 0, 0.16, 0.42)
}

// 2. Colonnade: classical Greco-Roman peristyle colonnade porch with stepped stylobate,
// fluted columns with capitals, architrave entablature, and triangular pediment roof.
func templBuildColonnade(bs *templBuilderSet, w, d, h, weathered float64, rng *templRNG) {
	// 3-step crepidoma + stylobate platform.
	stepH := h * 0.042
	stylobateY := stepH * 3.0
	bs.accent.AddBox(-w*0.50, 0, -d*0.50, w*0.50, stepH, d*0.50)
	bs.stone.AddBox(-w*0.47, stepH, -d*0.47, w*0.47, stepH*2.0, d*0.47)
	bs.accent.AddBox(-w*0.44, stepH*2.0, -d*0.44, w*0.44, stylobateY, d*0.44)

	// Column layout: 6 across front/back, 7 along left/right sides.
	colsX := 6
	colsZ := 7
	colSpanX := w * 0.78
	colSpanZ := d * 0.80
	colH := h * 0.54
	colR := min(colSpanX/float64(colsX)*0.24, 0.34)
	entabY := stylobateY + colH

	for ix := 0; ix < colsX; ix++ {
		cx := templLerp(-colSpanX*0.5, colSpanX*0.5, float64(ix)/float64(colsX-1))
		for iz := 0; iz < colsZ; iz++ {
			if ix > 0 && ix < colsX-1 && iz > 0 && iz < colsZ-1 {
				continue // Peristyle ring only
			}
			cz := templLerp(-colSpanZ*0.5, colSpanZ*0.5, float64(iz)/float64(colsZ-1))
			jitterX := rng.Signed(0.01 * weathered)
			templAddClassicalColumn(bs, cx+jitterX, cz, stylobateY, colH, colR, 12)
		}
	}

	// Recessed inner cella sanctuary chamber with front entrance portal.
	cellaW := colSpanX * 0.62
	cellaD := colSpanZ * 0.62
	wallT := 0.36
	doorW := cellaW * 0.36
	doorH := colH * 0.68
	bs.stone.AddBox(-cellaW*0.5, stylobateY, -cellaD*0.5, cellaW*0.5, entabY, -cellaD*0.5+wallT)
	bs.stone.AddBox(-cellaW*0.5, stylobateY, -cellaD*0.5+wallT, -cellaW*0.5+wallT, entabY, cellaD*0.5)
	bs.stone.AddBox(cellaW*0.5-wallT, stylobateY, -cellaD*0.5+wallT, cellaW*0.5, entabY, cellaD*0.5)
	bs.stone.AddBox(-cellaW*0.5, stylobateY, cellaD*0.5-wallT, -doorW*0.5, entabY, cellaD*0.5)
	bs.stone.AddBox(doorW*0.5, stylobateY, cellaD*0.5-wallT, cellaW*0.5, entabY, cellaD*0.5)
	bs.stone.AddBox(-doorW*0.5, stylobateY+doorH, cellaD*0.5-wallT, doorW*0.5, entabY, cellaD*0.5)
	bs.trim.AddBox(-doorW*0.58, stylobateY+doorH-0.06, cellaD*0.5-0.12, doorW*0.58, stylobateY+doorH+0.12, cellaD*0.5+0.08)

	// Inner sacred brazier glowing through the cella portal.
	templAddBrazier(bs, 0, stylobateY, cellaD*0.18, 0.95)

	// Multi-tier entablature: architrave, triglyph frieze, projecting cornice.
	archH := h * 0.055
	friezeH := h * 0.060
	corniceH := h * 0.040
	roofBaseY := entabY + archH + friezeH + corniceH
	entW := colSpanX + colR*3.0
	entD := colSpanZ + colR*3.0

	bs.stone.AddBox(-entW*0.5, entabY, -entD*0.5, entW*0.5, entabY+archH, entD*0.5)
	bs.accent.AddBox(-entW*0.49, entabY+archH, -entD*0.49, entW*0.49, entabY+archH+friezeH, entD*0.49)
	// Decorative gold triglyph accents along front and back frieze.
	for i := 0; i < 9; i++ {
		tx := templLerp(-entW*0.44, entW*0.44, float64(i)/8.0)
		bs.trim.AddBox(tx-0.08, entabY+archH+0.04, entD*0.49, tx+0.08, entabY+archH+friezeH-0.04, entD*0.505)
		bs.trim.AddBox(tx-0.08, entabY+archH+0.04, -entD*0.505, tx+0.08, entabY+archH+friezeH-0.04, -entD*0.49)
	}
	bs.stone.AddTaperedBox(0, 0, entabY+archH+friezeH, roofBaseY, entW*1.01, entD*1.01, entW*1.07, entD*1.07)

	// Triangular pediment gable & pitched dark roof slabs.
	pedH := h - roofBaseY
	pedW := entW * 1.06
	pedD := entD * 1.05
	bs.stone.addTriangularPrismZ(0, roofBaseY, pedH*0.90, pedW*0.94, -pedD*0.48, pedD*0.48)
	// Recessed tympanum gold medallion on front pediment.
	bs.trim.AddCylinder(0, pedD*0.48+0.04, roofBaseY+pedH*0.24, roofBaseY+pedH*0.52, 0.36, 0.36, 12)

	// Pitched roof tile slopes overhanging the pediment.
	slopeLen := math.Hypot(pedW*0.54, pedH*0.94)
	slopeAng := math.Atan2(pedH*0.94, pedW*0.54)
	roofThick := 0.16
	midRoofY := roofBaseY + pedH*0.47 + 0.06
	bs.roof.AddOrientedBox([3]float64{pedW * 0.27, midRoofY, 0}, slopeLen, roofThick, pedD*1.03, 0, 0, -slopeAng)
	bs.roof.AddOrientedBox([3]float64{-pedW * 0.27, midRoofY, 0}, slopeLen, roofThick, pedD*1.03, 0, 0, slopeAng)

	// Apex and corner gold acroteria ornaments.
	for _, zSide := range []float64{-1, 1} {
		az := zSide * pedD * 0.49
		bs.trim.AddTaperedBox(0, az, roofBaseY+pedH*0.86, h, 0.34, 0.26, 0.12, 0.12)
		for _, xSide := range []float64{-1, 1} {
			bs.trim.AddTaperedBox(xSide*pedW*0.50, az, roofBaseY, roofBaseY+0.34, 0.26, 0.24, 0.12, 0.12)
		}
	}
}

// 3. Sanctum-Altar: raised ceremonial temple inner sanctum with concentric circular steps,
// 4 corner brazier pillars, ornate carved central altar table, and glowing relic basin.
func templBuildSanctumAltar(bs *templBuilderSet, w, d, h, weathered float64, rng *templRNG) {
	outerR := min(w, d) * 0.50
	stepH := h * 0.065
	daisY := stepH * 3.0

	// 3 concentric circular stepped dais tiers resting flush on y = 0.
	bs.accent.AddCylinder(0, 0, 0, stepH, outerR, outerR*0.985, 24)
	bs.stone.AddCylinder(0, 0, stepH, stepH*2.0, outerR*0.86, outerR*0.845, 24)
	bs.accent.AddCylinder(0, 0, stepH*2.0, daisY, outerR*0.72, outerR*0.71, 24)

	// Inlaid concentric gold/bronze ceremonial ring on the upper dais floor.
	bs.trim.AddCylinder(0, 0, daisY, daisY+0.035, outerR*0.64, outerR*0.63, 24)
	bs.stone.AddCylinder(0, 0, daisY+0.01, daisY+0.042, outerR*0.57, outerR*0.57, 24)

	// 4 corner ceremonial brazier pillars positioned around the dais perimeter.
	pillarDist := outerR * 0.62
	pillarH := h * 0.62
	for i := 0; i < 4; i++ {
		ang := math.Pi*0.25 + float64(i)*math.Pi*0.5
		px := pillarDist * math.Cos(ang)
		pz := pillarDist * math.Sin(ang)
		tilt := rng.Signed(0.012 * weathered)

		pBase := daisY
		plinthH := pillarH * 0.14
		shaftTop := pBase + pillarH*0.82
		capTop := pBase + pillarH

		bs.accent.AddTaperedBox(px, pz, pBase, pBase+plinthH, 0.72, 0.72, 0.56, 0.56)
		bs.stone.AddFlutedColumn(px+tilt, pz, pBase+plinthH, shaftTop, 0.22, 0.19, 8)
		bs.trim.AddCylinder(px+tilt, pz, shaftTop-0.06, shaftTop+0.04, 0.24, 0.26, 10)
		bs.stone.AddTaperedBox(px+tilt, pz, shaftTop, capTop, 0.44, 0.44, 0.62, 0.62)

		// Bronze fire bowl + glowing flame on top of each corner pillar.
		bowlY := capTop
		bs.trim.AddCylinder(px+tilt, pz, bowlY, bowlY+0.26, 0.20, 0.36, 10)
		bs.roof.AddCylinder(px+tilt, pz, bowlY+0.18, bowlY+0.24, 0.28, 0.30, 10)
		bs.glow.addFlame(px+tilt, bowlY+0.22, pz, 0.20, 0.52)
	}

	// Ornate carved central altar table.
	altarW := outerR * 0.66
	altarD := outerR * 0.42
	altarBaseY := daisY + 0.04
	altarH := h * 0.36

	// Stepped altar pedestal.
	bs.accent.AddTaperedBox(0, 0, altarBaseY, altarBaseY+altarH*0.20, altarW*1.12, altarD*1.14, altarW*0.96, altarD*0.98)
	// Carved central altar block with flanking gold relief pilasters.
	bodyY0 := altarBaseY + altarH*0.20
	bodyY1 := altarBaseY + altarH*0.78
	bs.stone.AddBox(-altarW*0.44, bodyY0, -altarD*0.42, altarW*0.44, bodyY1, altarD*0.42)
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			bs.trim.AddBox(
				sx*altarW*0.41-0.07, bodyY0, sz*altarD*0.39-0.07,
				sx*altarW*0.41+0.07, bodyY1, sz*altarD*0.39+0.07,
			)
		}
	}
	// Front & back gold carved medallion plaque.
	bs.trim.AddBox(-altarW*0.22, bodyY0+altarH*0.14, altarD*0.41, altarW*0.22, bodyY1-altarH*0.14, altarD*0.45)
	bs.trim.AddBox(-altarW*0.22, bodyY0+altarH*0.14, -altarD*0.45, altarW*0.22, bodyY1-altarH*0.14, -altarD*0.41)

	// Overhanging carved mensa top slab with corner ceremonial horns.
	mensaY1 := altarBaseY + altarH
	bs.accent.AddTaperedBox(0, 0, bodyY1, mensaY1, altarW*0.98, altarD*0.98, altarW*1.14, altarD*1.14)
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			bs.trim.AddTaperedBox(sx*altarW*0.50, sz*altarD*0.48, mensaY1, mensaY1+0.20, 0.18, 0.18, 0.06, 0.06)
		}
	}

	// Ornate bronze/gold relic basin atop the altar holding a luminous glowing relic orb/flame.
	basinY0 := mensaY1
	basinH := h * 0.14
	bs.trim.AddCylinder(0, 0, basinY0, basinY0+basinH*0.35, 0.24, 0.18, 12)
	bs.trim.AddCylinder(0, 0, basinY0+basinH*0.35, basinY0+basinH, 0.18, 0.44, 12)
	bs.roof.AddCylinder(0, 0, basinY0+basinH*0.76, basinY0+basinH*0.95, 0.34, 0.36, 12)
	// Luminous glowing relic core + flame plume.
	bs.glow.addFlame(0, basinY0+basinH*0.86, 0, 0.26, h*0.22)
}

// 4. Torii-Gate: traditional East Asian curved-lintel Torii shrine gate with tapered pillars,
// stone base pedestals, tie-beam (nuki), and upturned top lintel (kasagi).
func templBuildToriiGate(bs *templBuilderSet, w, d, h, weathered float64, rng *templRNG) {
	span := w * 0.56
	halfSpan := span * 0.5
	pillarBotR := min(0.28, w*0.048)
	pillarTopR := pillarBotR * 0.84
	pedestalH := h * 0.14
	nukiY := h * 0.72
	kasagiBaseY := h * 0.86
	lean := span * 0.045 // Subtle inward uchikorobi lean

	// Stone base pedestals (kamebara / nemaki) + slightly inward-leaning main pillars (hashira).
	for _, side := range []float64{-1, 1} {
		bx := side * halfSpan
		tx := side * (halfSpan - lean)
		// Stepped dark stone pedestal base resting flush on y = 0.
		bs.roof.AddCylinder(bx, 0, 0, pedestalH*0.45, pillarBotR*1.65, pillarBotR*1.52, 12)
		bs.accent.AddCylinder(bx, 0, pedestalH*0.45, pedestalH, pillarBotR*1.46, pillarBotR*1.20, 12)
		bs.trim.AddCylinder(bx, 0, pedestalH*0.92, pedestalH*1.04, pillarBotR*1.22, pillarBotR*1.12, 12)

		// Main tapered pillar shaft.
		p0 := [3]float64{bx, pedestalH * 0.95, 0}
		p1 := [3]float64{tx, kasagiBaseY, 0}
		bs.stone.AddCylinderBetween(p0, p1, pillarBotR, pillarTopR, 14)

		// Upper pillar collar ring (daiwa) right under shimaki.
		bs.roof.AddCylinder(tx, 0, kasagiBaseY-0.14, kasagiBaseY+0.02, pillarTopR*1.18, pillarTopR*1.18, 12)
	}

	// Lower horizontal tie-beam (nuki) penetrating both pillars with protruding ends and wedges.
	nukiLen := w * 0.82
	nukiH := h * 0.068
	nukiD := pillarBotR * 0.92
	bs.stone.AddBox(-nukiLen*0.5, nukiY-nukiH*0.5, -nukiD*0.5, nukiLen*0.5, nukiY+nukiH*0.5, nukiD*0.5)
	for _, side := range []float64{-1, 1} {
		// Bronze end caps and wooden wedges (kusabi) where nuki meets hashira.
		bs.trim.AddBox(side*nukiLen*0.5-0.06, nukiY-nukiH*0.54, -nukiD*0.56, side*nukiLen*0.5+0.06, nukiY+nukiH*0.54, nukiD*0.56)
		wx := side * (halfSpan - lean*0.80)
		bs.roof.AddBox(wx-pillarBotR*1.45, nukiY-nukiH*0.72, -nukiD*0.66, wx+pillarBotR*1.45, nukiY+nukiH*0.72, nukiD*0.66)
	}

	// Central suspended name plaque (gakuzuka) with gold frame between nuki and kasagi.
	plaqueW := span * 0.16
	plaqueD := nukiD * 1.15
	bs.roof.AddBox(-plaqueW*0.5, nukiY+nukiH*0.45, -plaqueD*0.5, plaqueW*0.5, kasagiBaseY+0.04, plaqueD*0.5)
	bs.trim.AddBox(-plaqueW*0.38, nukiY+nukiH*0.60, -plaqueD*0.56, plaqueW*0.38, kasagiBaseY-0.08, plaqueD*0.56)

	// Segmented curved upper lintel (shimaki + upturned kasagi + dark roof ridge cap).
	segs := 14
	kasagiHalfW := w * 0.50
	shimakiHalfW := w * 0.45
	shimakiH := h * 0.055
	kasagiH := h * 0.075
	lintelD := pillarBotR * 1.95
	upCurve := h * 0.085

	for i := 0; i < segs; i++ {
		t0 := -1.0 + 2.0*float64(i)/float64(segs)
		t1 := -1.0 + 2.0*float64(i+1)/float64(segs)
		tm := 0.5 * (t0 + t1)

		// Gentle upward curve toward wing tips (parabolic/quartic blend).
		lift := upCurve * (0.35*tm*tm + 0.65*tm*tm*tm*tm)
		slope := upCurve * (0.70*tm + 2.60*tm*tm*tm) / kasagiHalfW
		angZ := math.Atan(slope)

		segW := (2.0 * kasagiHalfW / float64(segs)) * 1.06
		cx := tm * kasagiHalfW
		cyKasagi := kasagiBaseY + shimakiH + kasagiH*0.5 + lift

		// Upper dark cap (kasagi)
		bs.roof.AddOrientedBox([3]float64{cx, cyKasagi, 0}, segW, kasagiH, lintelD*1.12, 0, 0, angZ)
		// Lower red/stone sub-lintel (shimaki)
		if math.Abs(tm)*kasagiHalfW <= shimakiHalfW {
			bs.stone.AddOrientedBox([3]float64{cx, cyKasagi - kasagiH*0.5 - shimakiH*0.45, 0}, segW, shimakiH, lintelD*0.86, 0, 0, angZ)
		}
		// Gold ridge trim strip along top spine.
		bs.trim.AddOrientedBox([3]float64{cx, cyKasagi + kasagiH*0.52, 0}, segW, 0.045, lintelD*0.36, 0, 0, angZ)
	}

	// Flanking pair of traditional stone lanterns (toro) with warm glowing light chambers.
	for _, side := range []float64{-1, 1} {
		lx := side * (halfSpan + pillarBotR*2.8)
		lz := d*0.24 + rng.Signed(0.03*weathered)
		bs.accent.AddTaperedBox(lx, lz, 0, 0.22, 0.54, 0.54, 0.40, 0.40)
		bs.accent.AddCylinder(lx, lz, 0.22, 0.88, 0.14, 0.12, 8)
		bs.accent.AddTaperedBox(lx, lz, 0.88, 1.02, 0.34, 0.34, 0.48, 0.48)
		// Glowing lantern fire box.
		bs.glow.AddBox(lx-0.14, 1.02, lz-0.14, lx+0.14, 1.30, lz+0.14)
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				bs.accent.AddBox(lx+sx*0.15-0.025, 1.02, lz+sz*0.15-0.025, lx+sx*0.15+0.025, 1.30, lz+sz*0.15+0.025)
			}
		}
		// Curved pagoda cap + finial on stone lantern.
		bs.roof.addPagodaRoofTier(lx, lz, 1.30, 1.56, 0.68, 0.12, 0.05)
		bs.trim.AddCylinder(lx, lz, 1.54, 1.70, 0.07, 0.01, 8)
	}
}

// 5. Pagoda: multi-tiered East Asian wooden/stone temple pagoda with upturned eaves on every tier,
// recessed gallery walls, central spire finial (sorin), and stone plinth.
func templBuildPagoda(bs *templBuilderSet, w, d, h float64, tiers int, weathered float64, rng *templRNG) {
	plinthH := min(1.15, h*0.12)
	spireH := min(2.4, h*0.18)
	storiesH := h - plinthH - spireH
	storyH := storiesH / float64(tiers)
	baseSpan := min(w, d)

	// Stepped stone foundation plinth with front approach stairs.
	bs.accent.AddTaperedBox(0, 0, 0, plinthH*0.55, baseSpan*0.96, baseSpan*0.96, baseSpan*0.90, baseSpan*0.90)
	bs.stone.AddTaperedBox(0, 0, plinthH*0.55, plinthH, baseSpan*0.86, baseSpan*0.86, baseSpan*0.82, baseSpan*0.82)
	// Front stairs up to ground gallery.
	stairW := baseSpan * 0.24
	for s := 0; s < 5; s++ {
		sy0 := float64(s) * (plinthH / 5.0)
		sy1 := sy0 + plinthH/5.0
		szF := baseSpan*0.52 - float64(s)*0.16
		bs.accent.AddBox(-stairW*0.5, sy0, szF-0.22, stairW*0.5, sy1, szF)
	}

	curY := plinthH
	var topWallW float64
	for i := 0; i < tiers; i++ {
		t := 0.0
		if tiers > 1 {
			t = float64(i) / float64(tiers-1)
		}
		// Each ascending story tapers gracefully.
		wallW := baseSpan * templLerp(0.58, 0.28, t)
		eaveW := wallW * 1.64
		galleryH := storyH * 0.56
		roofH := storyH * 0.44
		eaveLift := max(0.08, roofH*0.26)
		jitter := rng.Signed(0.008 * weathered)

		// Recessed gallery wall core.
		bs.stone.AddBox(-wallW*0.5+jitter, curY, -wallW*0.5, wallW*0.5+jitter, curY+galleryH, wallW*0.5)

		// Balustrade gallery deck around each upper tier.
		balW := wallW * 1.14
		bs.accent.AddBox(-balW*0.5, curY, -balW*0.5, balW*0.5, curY+galleryH*0.14, balW*0.5)
		bs.trim.AddBox(-balW*0.52, curY+galleryH*0.22, -balW*0.52, balW*0.52, curY+galleryH*0.27, balW*0.52)

		// Corner columns + bracket eave beams (dougong).
		colR := max(0.06, wallW*0.045)
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				bs.accent.AddCylinder(sx*wallW*0.48+jitter, sz*wallW*0.48, curY, curY+galleryH, colR, colR*0.92, 8)
				// Hanging gold wind-bell under each roof corner.
				bs.trim.AddCylinder(sx*eaveW*0.48, sz*eaveW*0.48, curY+galleryH-0.16, curY+galleryH+0.02, 0.045, 0.02, 6)
			}
		}

		// Warm glowing paper-lantern window panel on each face.
		winW := wallW * 0.24
		winH := galleryH * 0.44
		winY0 := curY + galleryH*0.30
		bs.glow.AddBox(-winW*0.5+jitter, winY0, wallW*0.49, winW*0.5+jitter, winY0+winH, wallW*0.52)
		bs.glow.AddBox(-winW*0.5+jitter, winY0, -wallW*0.52, winW*0.5+jitter, winY0+winH, -wallW*0.49)
		bs.glow.AddBox(wallW*0.49+jitter, winY0, -winW*0.5, wallW*0.52+jitter, winY0+winH, winW*0.5)
		bs.glow.AddBox(-wallW*0.52+jitter, winY0, -winW*0.5, -wallW*0.49+jitter, winY0+winH, winW*0.5)

		// Upturned pagoda roof for this tier.
		innerRoofW := wallW * 0.72
		if i == tiers-1 {
			innerRoofW = max(0.24, wallW*0.24)
		}
		bs.roof.addPagodaRoofTier(jitter, 0, curY+galleryH-0.06, curY+storyH+0.04, eaveW, innerRoofW, eaveLift)
		// Decorative gold hip-ridge trim cap at roof apex.
		bs.trim.AddTaperedBox(jitter, 0, curY+storyH-0.04, curY+storyH+0.08, innerRoofW*1.06, innerRoofW*1.06, innerRoofW*0.88, innerRoofW*0.88)

		topWallW = innerRoofW
		curY += storyH
	}

	// Central ornamental bronze/gold spire finial (sorin) with sacred rings and flame jewel.
	spireBaseY := curY
	bs.accent.AddTaperedBox(0, 0, spireBaseY, spireBaseY+spireH*0.16, topWallW*0.95, topWallW*0.95, topWallW*0.55, topWallW*0.55)
	bs.trim.AddCylinder(0, 0, spireBaseY+spireH*0.14, h-spireH*0.14, 0.10, 0.04, 10)
	// 5 concentric sacred rings along the spire shaft.
	for r := 0; r < 5; r++ {
		ry := spireBaseY + spireH*(0.24+float64(r)*0.11)
		rr := templLerp(0.26, 0.14, float64(r)/4.0)
		bs.trim.AddCylinder(0, 0, ry, ry+0.05, rr, rr*0.94, 12)
	}
	// Sacred flame jewel tip.
	bs.trim.AddCylinder(0, 0, h-spireH*0.18, h-spireH*0.06, 0.05, 0.13, 10)
	bs.trim.AddCylinder(0, 0, h-spireH*0.06, h, 0.13, 0.0, 10)
}

// 6. Pylon-Gate: monumental Egyptian battered-wall twin-tower temple pylon gateway with
// central portal lintel, recessed flagstaff niches, and flared cavetto cornice.
func templBuildPylonGate(bs *templBuilderSet, w, d, h, weathered float64, rng *templRNG) {
	pavingH := 0.22
	portalW := w * 0.24
	towerW := (w - portalW) * 0.5
	towerD := d * 0.72
	corniceH := h * 0.09
	towerBodyH := h - pavingH - corniceH

	// Broad stone threshold paving flush on y = 0.
	bs.accent.AddBox(-w*0.52, 0, -d*0.50, w*0.52, pavingH, d*0.50)

	// Twin massive battered-wall pylon towers.
	for _, side := range []float64{-1, 1} {
		tx := side * (portalW*0.5 + towerW*0.5)
		topW := towerW * 0.76
		topD := towerD * 0.64
		jitter := rng.Signed(0.015 * weathered)

		// Main trapezoidal battered tower body.
		bs.stone.AddTaperedBox(tx+jitter, 0, pavingH, pavingH+towerBodyH, towerW, towerD, topW, topD)

		// Torus roll molding band right below the flared cavetto cornice.
		torusY0 := pavingH + towerBodyH - 0.14
		torusY1 := pavingH + towerBodyH
		bs.trim.AddTaperedBox(tx+jitter, 0, torusY0, torusY1, topW*1.04, topD*1.06, topW*1.05, topD*1.07)

		// Flared Egyptian cavetto cornice crowning each tower.
		bs.accent.AddTaperedBox(tx+jitter, 0, torusY1, h-0.12, topW*1.02, topD*1.02, topW*1.18, topD*1.26)
		bs.roof.AddBox(tx+jitter-topW*0.59, h-0.12, -topD*0.63, tx+jitter+topW*0.59, h, topD*0.63)

		// Two recessed vertical flagstaff niches on the front (+Z) face with tall ceremonial flagstaffs.
		for _, nOff := range []float64{-0.22, 0.22} {
			nx := tx + nOff*towerW
			nicheW := towerW * 0.13
			nicheH := towerBodyH * 0.76
			// Recessed dark niche frame.
			bs.accent.AddBox(nx-nicheW*0.5, pavingH, towerD*0.36, nx+nicheW*0.5, pavingH+nicheH, towerD*0.48)
			// Tall ceremonial flagstaff pole anchored in the niche with bronze clamp bands.
			poleZ := towerD*0.46 + 0.06
			bs.roof.AddCylinder(nx, poleZ, pavingH, h*1.04, 0.085, 0.055, 10)
			for _, bandFrac := range []float64{0.25, 0.55, 0.82} {
				by := pavingH + towerBodyH*bandFrac
				bs.trim.AddCylinder(nx, poleZ, by-0.06, by+0.06, 0.11, 0.11, 10)
			}
			// Gold finial sphere/cone at top of flagstaff.
			bs.trim.AddCylinder(nx, poleZ, h*1.04, h*1.08, 0.11, 0.02, 8)
		}
	}

	// Central monumental portal gateway spanning between the twin towers.
	portalH := towerBodyH * 0.58
	lintelH := towerBodyH * 0.16
	portalD := towerD * 0.82
	jambW := portalW * 0.14

	// Portal stone jambs.
	bs.accent.AddBox(-portalW*0.5-0.04, pavingH, -portalD*0.5, -portalW*0.5+jambW, pavingH+portalH, portalD*0.5)
	bs.accent.AddBox(portalW*0.5-jambW, pavingH, -portalD*0.5, portalW*0.5+0.04, pavingH+portalH, portalD*0.5)

	// Heavy carved portal lintel + winged-sun-disc gold frieze + flared portal cornice.
	lintelY0 := pavingH + portalH
	lintelY1 := lintelY0 + lintelH
	bs.stone.AddBox(-portalW*0.56, lintelY0, -portalD*0.52, portalW*0.56, lintelY1, portalD*0.52)
	// Winged sun disc ornament in gold on the front face of the lintel.
	sunY := lintelY0 + lintelH*0.50
	bs.trim.AddCylinder(0, portalD*0.54, sunY-0.22, sunY+0.22, 0.24, 0.24, 12)
	bs.trim.AddBox(-portalW*0.42, sunY-0.11, portalD*0.50, portalW*0.42, sunY+0.11, portalD*0.56)
	// Portal cavetto cornice.
	bs.accent.AddTaperedBox(0, 0, lintelY1, lintelY1+corniceH*0.85, portalW*1.12, portalD*1.04, portalW*1.28, portalD*1.24)
	bs.trim.AddBox(-portalW*0.64, lintelY1+corniceH*0.78, -portalD*0.62, portalW*0.64, lintelY1+corniceH*0.92, portalD*0.62)

	// Flanking twin ceremonial brazier pedestals in front of the portal.
	for _, side := range []float64{-1, 1} {
		templAddBrazier(bs, side*(portalW*0.68), pavingH, d*0.44, 1.15)
	}
}

// 7. Temple-Courtyard: complete miniature ancient temple complex diorama combining paved
// courtyard floor, flanking colonnades/pillars, entrance gateway, central sanctum altar,
// rear sanctuary shrine, and glowing braziers.
func templBuildCourtyard(bs *templBuilderSet, w, d, h, weathered float64, rng *templRNG) {
	floorH := 0.28

	// Paved flagstone courtyard foundation plinth flush on y = 0.
	bs.accent.AddTaperedBox(0, 0, 0, floorH, w, d, w*0.985, d*0.985)

	// Central ceremonial processional walkway inlaid with stone & gold border strips.
	walkW := w * 0.22
	bs.stone.AddBox(-walkW*0.5, floorH, -d*0.44, walkW*0.5, floorH+0.05, d*0.48)
	for _, side := range []float64{-1, 1} {
		bs.trim.AddBox(side*walkW*0.5-0.05, floorH, -d*0.42, side*walkW*0.5+0.05, floorH+0.06, d*0.46)
	}

	// Perimeter low stone courtyard walls on left, right, and rear edges.
	wallH := h * 0.20
	wallT := 0.36
	bs.stone.AddBox(-w*0.48, floorH, -d*0.48, w*0.48, floorH+wallH, -d*0.48+wallT)
	bs.stone.AddBox(-w*0.48, floorH, -d*0.48, -w*0.48+wallT, floorH+wallH, d*0.42)
	bs.stone.AddBox(w*0.48-wallT, floorH, -d*0.48, w*0.48, floorH+wallH, d*0.42)

	// Front monumental entrance gateway (+Z edge) with twin pylon piers and curved lintel.
	gateZ := d * 0.43
	gateSpan := w * 0.26
	gateH := h * 0.68
	pierW := w * 0.13
	pierD := d * 0.11
	for _, side := range []float64{-1, 1} {
		px := side * (gateSpan*0.5 + pierW*0.5)
		bs.stone.AddTaperedBox(px, gateZ, floorH, floorH+gateH*0.86, pierW, pierD, pierW*0.84, pierD*0.82)
		bs.accent.AddTaperedBox(px, gateZ, floorH+gateH*0.86, floorH+gateH, pierW*0.86, pierD*0.86, pierW*1.04, pierD*1.06)
		bs.trim.AddBox(px-pierW*0.44, floorH+gateH*0.82, gateZ-pierD*0.44, px+pierW*0.44, floorH+gateH*0.87, gateZ+pierD*0.44)
	}
	// Gateway lintel beam + roof cap.
	bs.stone.AddBox(-gateSpan*0.62, floorH+gateH*0.66, gateZ-pierD*0.42, gateSpan*0.62, floorH+gateH*0.82, gateZ+pierD*0.42)
	bs.trim.AddBox(-gateSpan*0.42, floorH+gateH*0.71, gateZ+pierD*0.40, gateSpan*0.42, floorH+gateH*0.77, gateZ+pierD*0.46)
	bs.roof.AddTaperedBox(0, gateZ, floorH+gateH*0.82, floorH+gateH*0.95, gateSpan*1.38, pierD*1.05, gateSpan*1.12, pierD*0.72)

	// Front approach stairs outside the entrance gateway.
	for s := 0; s < 3; s++ {
		sy0 := float64(s) * (floorH / 3.0)
		sy1 := sy0 + floorH/3.0
		sz := d*0.50 + float64(2-s)*0.22
		bs.accent.AddBox(-gateSpan*0.56, sy0, d*0.48, gateSpan*0.56, sy1, sz)
	}

	// Flanking left and right covered colonnade galleries.
	colCount := 5
	colH := h * 0.46
	colZ0 := -d * 0.30
	colZ1 := d * 0.28
	for _, side := range []float64{-1, 1} {
		colX := side * (w * 0.34)
		wallX := side * (w * 0.46)
		for i := 0; i < colCount; i++ {
			cz := templLerp(colZ0, colZ1, float64(i)/float64(colCount-1))
			templAddClassicalColumn(bs, colX, cz, floorH, colH, 0.22, 10)
		}
		// Architrave beam + pitched tile colonnade roof connecting outer wall to columns.
		beamY := floorH + colH
		bs.stone.AddBox(min(colX, wallX)-0.24, beamY, colZ0-0.45, max(colX, wallX)+0.24, beamY+0.28, colZ1+0.45)
		bs.roof.AddTaperedBox(0.5*(colX+wallX), 0.5*(colZ0+colZ1), beamY+0.28, beamY+0.68, math.Abs(wallX-colX)+0.85, (colZ1-colZ0)+1.2, math.Abs(wallX-colX)+0.35, (colZ1-colZ0)+0.8)
	}

	// Rear raised sanctuary shrine temple backdrop (-Z end).
	shrineZ := -d * 0.33
	shrineW := w * 0.42
	shrineD := d * 0.22
	shrineBaseY := floorH + 0.52
	shrineH := h - shrineBaseY

	bs.accent.AddTaperedBox(0, shrineZ, floorH, shrineBaseY, shrineW*1.12, shrineD*1.18, shrineW*1.04, shrineD*1.08)
	// Rear shrine columns (4 across front) + sanctuary back wall + pediment roof.
	sColH := shrineH * 0.56
	for i := 0; i < 4; i++ {
		cx := templLerp(-shrineW*0.42, shrineW*0.42, float64(i)/3.0)
		templAddClassicalColumn(bs, cx, shrineZ+shrineD*0.42, shrineBaseY, sColH, 0.20, 10)
	}
	bs.stone.AddBox(-shrineW*0.46, shrineBaseY, shrineZ-shrineD*0.44, shrineW*0.46, shrineBaseY+sColH, shrineZ-shrineD*0.24)
	bs.stone.AddBox(-shrineW*0.48, shrineBaseY+sColH, shrineZ-shrineD*0.46, shrineW*0.48, shrineBaseY+sColH+0.34, shrineZ+shrineD*0.48)
	bs.roof.addTriangularPrismZ(0, shrineBaseY+sColH+0.34, shrineH-sColH-0.34, shrineW*1.08, shrineZ-shrineD*0.50, shrineZ+shrineD*0.52)
	bs.trim.AddTaperedBox(0, shrineZ+shrineD*0.50, h-0.28, h, 0.26, 0.20, 0.08, 0.08)

	// Central raised sanctum altar embedded in the courtyard center.
	var altar templBuilderSet
	templBuildSanctumAltar(&altar, w*0.32, d*0.30, h*0.44, weathered, rng)
	templAppendSet(bs, &altar, [3]float64{0, floorH, d * 0.03}, 0, 0, 0, 1.0)

	// 4 courtyard standing braziers flanking the ceremonial processional walkway.
	for _, side := range []float64{-1, 1} {
		for _, zPos := range []float64{d * 0.28, -d * 0.16} {
			templAddBrazier(bs, side*(w*0.18), floorH, zPos, 0.95)
		}
	}
}

// BuildTempleSceneDoc builds an NSGo Game v4 SceneDoc showcasing the generated ancient
// temple GLB under golden-hour sunlit monumental lighting with automatic hero framing.
func BuildTempleSceneDoc(glbRelPath string, stats TempleStats) *sceneformat.SceneDoc {
	cx := 0.5 * (stats.Bounds.Min[0] + stats.Bounds.Max[0])
	cy := 0.5 * (stats.Bounds.Min[1] + stats.Bounds.Max[1])
	cz := 0.5 * (stats.Bounds.Min[2] + stats.Bounds.Max[2])

	spanX := max(1.0, stats.Bounds.Max[0]-stats.Bounds.Min[0])
	spanY := max(1.0, stats.Bounds.Max[1]-stats.Bounds.Min[1])
	spanZ := max(1.0, stats.Bounds.Max[2]-stats.Bounds.Min[2])
	radius := 0.5 * math.Sqrt(spanX*spanX+spanY*spanY+spanZ*spanZ)
	dist := max(4.2, radius*2.55)

	az := 0.48 // ~27.5 deg front-right hero angle
	el := 0.26 // ~15 deg monumental elevation
	camX := cx + dist*math.Sin(az)*math.Cos(el)
	camY := max(1.1, cy+dist*math.Sin(el))
	camZ := cz + dist*math.Cos(az)*math.Cos(el)
	camPitch, camYaw := templLookAtEuler(camX, camY, camZ, cx, cy*0.92, cz)

	fov := float32(45)
	near := float32(0.05)
	far := float32(max(180.0, dist*14.0))

	ambInt := float32(0.38)
	iblInt := float32(0.55)
	expVal := float32(1.05)
	fogDensity := float32(scenescatter.Round6(0.006 + 0.008*stats.Weathered))
	fogMaxOp := float32(0.65)

	sunInt := float32(3.1)
	skyFillInt := float32(0.75)
	brazierInt := float32(2.8)

	modelID := "temple_" + strings.ReplaceAll(stats.Type, "-", "_")

	objects := []sceneformat.ObjectDoc{
		{
			ID:   "hero_cam",
			Name: "Hero Camera",
			X:    templRoundF32(camX),
			Y:    templRoundF32(camY),
			PosZ: templRoundF32(camZ),
			RotX: templRoundF32(camPitch),
			RotY: templRoundF32(camYaw),
			Camera: &sceneformat.Camera3DDoc{
				FOV:     &fov,
				Near:    &near,
				Far:     &far,
				Current: true,
			},
		},
		{
			ID:   "golden_sun",
			Name: "Golden Hour Sun",
			X:    templRoundF32(cx + dist*0.9),
			Y:    templRoundF32(cy + dist*0.75),
			PosZ: templRoundF32(cz + dist*0.8),
			RotX: -0.42,
			RotY: 0.78,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     "#ffd28a",
				Intensity: &sunInt,
				Shadows:   true,
			},
		},
		{
			ID:   "sky_bounce",
			Name: "Warm Sky Bounce",
			X:    templRoundF32(cx - dist*0.9),
			Y:    templRoundF32(cy + dist*0.6),
			PosZ: templRoundF32(cz - dist*0.7),
			RotX: -0.32,
			RotY: -2.25,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     "#88a8d8",
				Intensity: &skyFillInt,
			},
		},
		{
			ID:   "brazier_light",
			Name: "Sanctum Brazier Glow",
			X:    templRoundF32(cx),
			Y:    templRoundF32(max(1.4, spanY*0.42)),
			PosZ: templRoundF32(cz + spanZ*0.18),
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightPoint,
				Color:     "#ff9c3b",
				Intensity: &brazierInt,
				Range:     templRoundF32(max(8.0, radius*2.5)),
			},
		},
		{
			ID:    modelID,
			Name:  "Ancient Temple " + stats.Type,
			Model: glbRelPath,
		},
	}

	return &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    "Ancient Temple - " + stats.Type + " (" + stats.Style + ")",
		Environment: &sceneformat.EnvironmentDoc{
			Sky: &sceneformat.SkyDoc{
				Kind:    "gradient",
				Zenith:  "#2b4b7e",
				Horizon: "#f2b872",
				Ground:  "#4a3828",
			},
			AmbientColor:     "#cfa97c",
			AmbientIntensity: &ambInt,
			IBLIntensity:     &iblInt,
			Fog: &sceneformat.FogDoc{
				Mode:       sceneformat.FogExp2,
				Color:      "#e5ba86",
				Density:    fogDensity,
				MaxOpacity: &fogMaxOp,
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

// BuildTempleSceneYAML builds, validates, and encodes the companion NSGo Game v4
// `.scene.yaml` for a generated ancient temple asset.
func BuildTempleSceneYAML(glbRelPath string, stats TempleStats) ([]byte, error) {
	doc := BuildTempleSceneDoc(glbRelPath, stats)
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate temple scene: %w", err)
	}
	raw, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode temple scene: %w", err)
	}
	return raw, nil
}

func templLookAtEuler(cx, cy, cz, tx, ty, tz float64) (pitch, yaw float64) {
	dx, dy, dz := tx-cx, ty-cy, tz-cz
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist < 1e-9 {
		return 0, 0
	}
	ux, uy, uz := dx/dist, dy/dist, dz/dist
	pitch = math.Asin(templClamp(uy, -1, 1))
	yaw = math.Atan2(-ux, -uz)
	return pitch, yaw
}

func templRoundF32(v float64) float32 {
	r := math.Round(v*10000) / 10000
	if r == 0 {
		return 0
	}
	return float32(r)
}
