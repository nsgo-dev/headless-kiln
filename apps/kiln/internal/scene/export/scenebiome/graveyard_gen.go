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

// Supported procedural gothic graveyard preset types for BuildGraveyard.
const (
	GraveyardTypeHeadstone    = "headstone"
	GraveyardTypeObelisk      = "obelisk"
	GraveyardTypeCrypt        = "crypt"
	GraveyardTypeIronFence    = "iron-fence"
	GraveyardTypeCemeteryGate = "cemetery-gate"
	GraveyardTypeStoneCoffin  = "stone-coffin"
	GraveyardTypeDeadTree     = "dead-tree"
	GraveyardTypeCemeteryPlot = "cemetery-plot"
)

// Defaults for procedural gothic graveyard generation.
const (
	DefaultGraveyardType      = GraveyardTypeHeadstone
	DefaultGraveyardWeathered = 0.5
	DefaultGraveyardSeed      = int64(1)
)

// GraveyardTypes returns all 8 supported gothic graveyard presets in canonical order.
func GraveyardTypes() []string {
	return []string{
		GraveyardTypeHeadstone,
		GraveyardTypeObelisk,
		GraveyardTypeCrypt,
		GraveyardTypeIronFence,
		GraveyardTypeCemeteryGate,
		GraveyardTypeStoneCoffin,
		GraveyardTypeDeadTree,
		GraveyardTypeCemeteryPlot,
	}
}

// GraveyardSpec configures procedural gothic graveyard asset generation.
// Generated assets rest flush on y = 0 with deterministic geometry, UVs,
// unit normals, tangents, and distinct PBR materials.
type GraveyardSpec struct {
	Type              string  `json:"type,omitempty"`
	Width             float64 `json:"width,omitempty"`
	Depth             float64 `json:"depth,omitempty"`
	Height            float64 `json:"height,omitempty"`
	Weathered         float64 `json:"weathered,omitempty"`
	WeatheredExplicit bool    `json:"-"`
	Seed              int64   `json:"seed,omitempty"`
}

// GraveyardStats summarizes a generated procedural gothic graveyard asset.
type GraveyardStats struct {
	Type        string         `json:"type"`
	Width       float64        `json:"width"`
	Depth       float64        `json:"depth"`
	Height      float64        `json:"height"`
	Weathered   float64        `json:"weathered"`
	Seed        int64          `json:"seed"`
	Vertices    int            `json:"vertices"`
	Triangles   int            `json:"triangles"`
	Materials   []string       `json:"materials"`
	Bounds      scenecore4.Box `json:"bounds"`
	HasUVs      bool           `json:"hasUVs"`
	HasTangents bool           `json:"hasTangents"`
}

type graveDefaults struct {
	Width  float64 `json:"-" yaml:"-" xml:"-"`
	Depth  float64 `json:"-" yaml:"-" xml:"-"`
	Height float64 `json:"-" yaml:"-" xml:"-"`
}

func graveDefaultDims(preset string) (graveDefaults, bool) {
	switch preset {
	case GraveyardTypeHeadstone:
		return graveDefaults{Width: 0.80, Depth: 0.38, Height: 1.35}, true
	case GraveyardTypeObelisk:
		return graveDefaults{Width: 1.10, Depth: 1.10, Height: 3.60}, true
	case GraveyardTypeCrypt:
		return graveDefaults{Width: 3.60, Depth: 4.40, Height: 3.80}, true
	case GraveyardTypeIronFence:
		return graveDefaults{Width: 2.40, Depth: 0.36, Height: 1.65}, true
	case GraveyardTypeCemeteryGate:
		return graveDefaults{Width: 4.20, Depth: 0.80, Height: 3.60}, true
	case GraveyardTypeStoneCoffin:
		return graveDefaults{Width: 1.10, Depth: 2.25, Height: 1.05}, true
	case GraveyardTypeDeadTree:
		return graveDefaults{Width: 2.80, Depth: 2.80, Height: 4.20}, true
	case GraveyardTypeCemeteryPlot:
		return graveDefaults{Width: 6.80, Depth: 6.80, Height: 4.20}, true
	default:
		return graveDefaults{}, false
	}
}

type graveResolvedSpec struct {
	preset    string
	width     float64
	depth     float64
	height    float64
	defDims   graveDefaults
	weathered float64
	seed      int64
}

func graveResolveSpec(spec GraveyardSpec) (graveResolvedSpec, error) {
	preset := strings.ToLower(strings.TrimSpace(spec.Type))
	if preset == "" {
		preset = DefaultGraveyardType
	}
	defs, ok := graveDefaultDims(preset)
	if !ok {
		return graveResolvedSpec{}, fmt.Errorf("scene: unsupported graveyard type %q (want one of: %s)", spec.Type, strings.Join(GraveyardTypes(), ", "))
	}

	w := spec.Width
	if w == 0 {
		w = defs.Width
	} else if !graveIsPosFinite(w) {
		return graveResolvedSpec{}, fmt.Errorf("scene: graveyard width must be positive, got %v", spec.Width)
	}

	d := spec.Depth
	if d == 0 {
		d = defs.Depth
	} else if !graveIsPosFinite(d) {
		return graveResolvedSpec{}, fmt.Errorf("scene: graveyard depth must be positive, got %v", spec.Depth)
	}

	h := spec.Height
	if h == 0 {
		h = defs.Height
	} else if !graveIsPosFinite(h) {
		return graveResolvedSpec{}, fmt.Errorf("scene: graveyard height must be positive, got %v", spec.Height)
	}

	weathered := spec.Weathered
	if !spec.WeatheredExplicit && weathered == 0 {
		weathered = DefaultGraveyardWeathered
	}
	if math.IsNaN(weathered) || math.IsInf(weathered, 0) || weathered < 0 || weathered > 1 {
		return graveResolvedSpec{}, fmt.Errorf("scene: graveyard weathered must be in [0, 1], got %v", spec.Weathered)
	}

	seed := spec.Seed
	if seed == 0 {
		seed = DefaultGraveyardSeed
	}

	return graveResolvedSpec{
		preset:    preset,
		width:     w,
		depth:     d,
		height:    h,
		defDims:   defs,
		weathered: weathered,
		seed:      seed,
	}, nil
}

func graveIsPosFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

// graveRNG is a deterministic splitmix64/xorshift64* PRNG for graveyard generation.
type graveRNG struct {
	state uint64
}

func graveNewRNG(seed int64) *graveRNG {
	s := uint64(seed) ^ 0x4752415645594152
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	r := &graveRNG{state: s}
	r.NextU64()
	r.NextU64()
	return r
}

func (r *graveRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *graveRNG) Unit() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *graveRNG) RangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.Unit()
}

func (r *graveRNG) Signed(amp float64) float64 {
	return (r.Unit()*2.0 - 1.0) * amp
}

func (r *graveRNG) Intn(n int) int {
	if n <= 1 {
		return 0
	}
	return int(r.NextU64() % uint64(n))
}

// graveMeshBuilder accumulates positions, normals, UVs, and triangle indices for one material slot.
type graveMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

type graveBuilderSet struct {
	granite graveMeshBuilder
	moss    graveMeshBuilder
	iron    graveMeshBuilder
	bark    graveMeshBuilder
	glow    graveMeshBuilder
	earth   graveMeshBuilder
}

func graveVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func graveVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func graveVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func graveVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func graveVecDot(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func graveVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func graveVecNorm(a [3]float64) [3]float64 {
	l := graveVecLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func graveRotEuler(p [3]float64, rx, ry, rz float64) [3]float64 {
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

func graveClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func graveLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func graveToVec3(p [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])}
}

func (b *graveMeshBuilder) AddTri(a, c, d [3]float64, uvA, uvC, uvD [2]float64) {
	n := graveVecNorm(graveVecCross(graveVecSub(c, a), graveVecSub(d, a)))
	if graveVecLen(graveVecCross(graveVecSub(c, a), graveVecSub(d, a))) < 1e-12 {
		return
	}
	base := uint32(len(b.Pos))
	nv := graveToVec3(n)
	b.Pos = append(b.Pos, graveToVec3(a), graveToVec3(c), graveToVec3(d))
	b.Nrm = append(b.Nrm, nv, nv, nv)
	b.Uv = append(b.Uv,
		math3d.Vec2{X: float32(uvA[0]), Y: float32(uvA[1])},
		math3d.Vec2{X: float32(uvC[0]), Y: float32(uvC[1])},
		math3d.Vec2{X: float32(uvD[0]), Y: float32(uvD[1])},
	)
	b.Idx = append(b.Idx, base, base+1, base+2)
}

func (b *graveMeshBuilder) AddQuad(p0, p1, p2, p3 [3]float64, uScale, vScale float64) {
	b.AddTri(p0, p1, p2, [2]float64{0, 0}, [2]float64{uScale, 0}, [2]float64{uScale, vScale})
	b.AddTri(p0, p2, p3, [2]float64{0, 0}, [2]float64{uScale, vScale}, [2]float64{0, vScale})
}

// addBox adds an axis-aligned box spanning [x0,x1] x [y0,y1] x [z0,z1].
func (b *graveMeshBuilder) AddBox(x0, y0, z0, x1, y1, z1 float64) {
	b.AddOrientedBox(
		[3]float64{0.5 * (x0 + x1), 0.5 * (y0 + y1), 0.5 * (z0 + z1)},
		math.Abs(x1-x0), math.Abs(y1-y0), math.Abs(z1-z0),
		0, 0, 0,
	)
}

// addOrientedBox adds a box centered at center with full extents (sx, sy, sz) rotated by (rx, ry, rz).
func (b *graveMeshBuilder) AddOrientedBox(center [3]float64, sx, sy, sz, rx, ry, rz float64) {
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
		pts[i] = graveVecAdd(center, graveRotEuler(lp, rx, ry, rz))
	}
	// +Z front, -Z back, +X right, -X left, +Y top, -Y bottom (CCW outward)
	b.AddQuad(pts[4], pts[5], pts[6], pts[7], sx, sy)
	b.AddQuad(pts[1], pts[0], pts[3], pts[2], sx, sy)
	b.AddQuad(pts[5], pts[1], pts[2], pts[6], sz, sy)
	b.AddQuad(pts[0], pts[4], pts[7], pts[3], sz, sy)
	b.AddQuad(pts[7], pts[6], pts[2], pts[3], sx, sz)
	b.AddQuad(pts[0], pts[1], pts[5], pts[4], sx, sz)
}

// addTaperedBox adds a 4-sided frustum centered at (cx, cz) from y0 to y1.
func (b *graveMeshBuilder) AddTaperedBox(cx, cz, y0, y1, w0, d0, w1, d1 float64) {
	if y1 <= y0+1e-6 {
		return
	}
	hw0, hd0 := w0*0.5, d0*0.5
	hw1, hd1 := w1*0.5, d1*0.5
	pts := [8][3]float64{
		{cx - hw0, y0, cz - hd0}, // 0
		{cx + hw0, y0, cz - hd0}, // 1
		{cx + hw1, y1, cz - hd1}, // 2
		{cx - hw1, y1, cz - hd1}, // 3
		{cx - hw0, y0, cz + hd0}, // 4
		{cx + hw0, y0, cz + hd0}, // 5
		{cx + hw1, y1, cz + hd1}, // 6
		{cx - hw1, y1, cz + hd1}, // 7
	}
	h := y1 - y0
	b.AddQuad(pts[4], pts[5], pts[6], pts[7], max(w0, w1), h)
	b.AddQuad(pts[1], pts[0], pts[3], pts[2], max(w0, w1), h)
	b.AddQuad(pts[5], pts[1], pts[2], pts[6], max(d0, d1), h)
	b.AddQuad(pts[0], pts[4], pts[7], pts[3], max(d0, d1), h)
	if w1 > 1e-6 && d1 > 1e-6 {
		b.AddQuad(pts[7], pts[6], pts[2], pts[3], w1, d1)
	}
	if w0 > 1e-6 && d0 > 1e-6 {
		b.AddQuad(pts[0], pts[1], pts[5], pts[4], w0, d0)
	}
}

// addPyramid adds a 4-sided pyramid from y0 (base w x d) to apex at (cx, y1, cz).
func (b *graveMeshBuilder) AddPyramid(cx, cz, y0, y1, w, d float64) {
	hw, hd := w*0.5, d*0.5
	p0 := [3]float64{cx - hw, y0, cz - hd}
	p1 := [3]float64{cx + hw, y0, cz - hd}
	p2 := [3]float64{cx + hw, y0, cz + hd}
	p3 := [3]float64{cx - hw, y0, cz + hd}
	apex := [3]float64{cx, y1, cz}
	h := math.Abs(y1 - y0)
	b.AddTri(p3, p2, apex, [2]float64{0, 0}, [2]float64{w, 0}, [2]float64{w * 0.5, h})
	b.AddTri(p1, p0, apex, [2]float64{0, 0}, [2]float64{w, 0}, [2]float64{w * 0.5, h})
	b.AddTri(p2, p1, apex, [2]float64{0, 0}, [2]float64{d, 0}, [2]float64{d * 0.5, h})
	b.AddTri(p0, p3, apex, [2]float64{0, 0}, [2]float64{d, 0}, [2]float64{d * 0.5, h})
	b.AddQuad(p0, p1, p2, p3, w, d)
}

// addCylinderBetween adds a smooth-sided tapered cylinder between p0 and p1 with end caps.
func (b *graveMeshBuilder) AddCylinderBetween(p0, p1 [3]float64, r0, r1 float64, segs int) {
	axis := graveVecSub(p1, p0)
	length := graveVecLen(axis)
	if length < 1e-6 || (r0 < 1e-6 && r1 < 1e-6) {
		return
	}
	if segs < 3 {
		segs = 6
	}
	dir := graveVecScale(axis, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(graveVecDot(dir, ref)) > 0.92 {
		ref = [3]float64{1, 0, 0}
	}
	uAxis := graveVecNorm(graveVecCross(ref, dir))
	vAxis := graveVecNorm(graveVecCross(dir, uAxis))

	ring0 := make([][3]float64, segs)
	ring1 := make([][3]float64, segs)
	for i := range segs {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := graveVecAdd(graveVecScale(uAxis, ca), graveVecScale(vAxis, sa))
		ring0[i] = graveVecAdd(p0, graveVecScale(radial, r0))
		ring1[i] = graveVecAdd(p1, graveVecScale(radial, r1))
	}

	perim := math.Pi * (r0 + r1)
	for i := range segs {
		j := (i + 1) % segs
		u0 := float64(i) / float64(segs) * perim
		u1 := float64(i+1) / float64(segs) * perim
		if r0 > 1e-6 && r1 > 1e-6 {
			b.AddTri(ring0[i], ring0[j], ring1[j], [2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{u1, length})
			b.AddTri(ring0[i], ring1[j], ring1[i], [2]float64{u0, 0}, [2]float64{u1, length}, [2]float64{u0, length})
		} else if r0 > 1e-6 {
			b.AddTri(ring0[i], ring0[j], p1, [2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{0.5 * (u0 + u1), length})
		} else {
			b.AddTri(p0, ring1[j], ring1[i], [2]float64{0.5 * (u0 + u1), 0}, [2]float64{u1, length}, [2]float64{u0, length})
		}
	}

	if r0 > 1e-6 {
		for i := range segs {
			j := (i + 1) % segs
			b.AddTri(p0, ring0[j], ring0[i], [2]float64{0.5, 0.5}, [2]float64{1, 0.5}, [2]float64{0.5, 1})
		}
	}
	if r1 > 1e-6 {
		for i := range segs {
			j := (i + 1) % segs
			b.AddTri(p1, ring1[i], ring1[j], [2]float64{0.5, 0.5}, [2]float64{0.5, 1}, [2]float64{1, 0.5})
		}
	}
}

// addExtrudedProfileZ extrudes a 2D counter-clockwise polygon in the XY plane from z0 to z1.
func (b *graveMeshBuilder) addExtrudedProfileZ(poly [][2]float64, z0, z1 float64) {
	if len(poly) < 3 || z1 <= z0+1e-6 {
		return
	}
	cx, cy := 0.0, 0.0
	for _, p := range poly {
		cx += p[0]
		cy += p[1]
	}
	cx /= float64(len(poly))
	cy /= float64(len(poly))

	depth := z1 - z0
	n := len(poly)
	for i := range n {
		j := (i + 1) % n
		a, c := poly[i], poly[j]
		edgeLen := math.Hypot(c[0]-a[0], c[1]-a[1])
		// Side quad
		p0 := [3]float64{a[0], a[1], z0}
		p1 := [3]float64{c[0], c[1], z0}
		p2 := [3]float64{c[0], c[1], z1}
		p3 := [3]float64{a[0], a[1], z1}
		b.AddQuad(p1, p0, p3, p2, edgeLen, depth)

		// Front (+Z) cap
		b.AddTri(
			[3]float64{cx, cy, z1},
			[3]float64{a[0], a[1], z1},
			[3]float64{c[0], c[1], z1},
			[2]float64{cx, cy}, [2]float64{a[0], a[1]}, [2]float64{c[0], c[1]},
		)
		// Back (-Z) cap
		b.AddTri(
			[3]float64{cx, cy, z0},
			[3]float64{c[0], c[1], z0},
			[3]float64{a[0], a[1], z0},
			[2]float64{cx, cy}, [2]float64{c[0], c[1]}, [2]float64{a[0], a[1]},
		)
	}
}

// transformAll applies a rotation about pivot followed by translation to all vertices and normals.
func (b *graveMeshBuilder) transformAll(pivot [3]float64, rx, ry, rz float64, offset [3]float64) {
	for i := range b.Pos {
		p := [3]float64{float64(b.Pos[i].X), float64(b.Pos[i].Y), float64(b.Pos[i].Z)}
		p = graveVecSub(p, pivot)
		p = graveRotEuler(p, rx, ry, rz)
		p = graveVecAdd(p, pivot)
		p = graveVecAdd(p, offset)
		b.Pos[i] = graveToVec3(p)

		n := [3]float64{float64(b.Nrm[i].X), float64(b.Nrm[i].Y), float64(b.Nrm[i].Z)}
		n = graveVecNorm(graveRotEuler(n, rx, ry, rz))
		b.Nrm[i] = graveToVec3(n)
	}
}

func (b *graveMeshBuilder) ScaleShift(sx, sy, sz, dy float64) {
	invX := 1.0 / sx
	invY := 1.0 / sy
	invZ := 1.0 / sz
	for i := range b.Pos {
		b.Pos[i] = math3d.Vec3{
			X: float32(float64(b.Pos[i].X) * sx),
			Y: float32(float64(b.Pos[i].Y)*sy + dy),
			Z: float32(float64(b.Pos[i].Z) * sz),
		}
		n := graveVecNorm([3]float64{
			float64(b.Nrm[i].X) * invX,
			float64(b.Nrm[i].Y) * invY,
			float64(b.Nrm[i].Z) * invZ,
		})
		b.Nrm[i] = graveToVec3(n)
	}
}

func (b *graveMeshBuilder) InternalAppendFrom(src *graveMeshBuilder, offset [3]float64, rx, ry, rz float64, scale float64) {
	if len(src.Pos) == 0 || len(src.Idx) == 0 {
		return
	}
	base := uint32(len(b.Pos))
	for i := range src.Pos {
		p := [3]float64{float64(src.Pos[i].X) * scale, float64(src.Pos[i].Y) * scale, float64(src.Pos[i].Z) * scale}
		p = graveVecAdd(graveRotEuler(p, rx, ry, rz), offset)
		b.Pos = append(b.Pos, graveToVec3(p))

		n := [3]float64{float64(src.Nrm[i].X), float64(src.Nrm[i].Y), float64(src.Nrm[i].Z)}
		n = graveVecNorm(graveRotEuler(n, rx, ry, rz))
		b.Nrm = append(b.Nrm, graveToVec3(n))
		b.Uv = append(b.Uv, src.Uv[i])
	}
	for _, idx := range src.Idx {
		b.Idx = append(b.Idx, base+idx)
	}
}

func graveAppendSet(dst, src *graveBuilderSet, offset [3]float64, rx, ry, rz, scale float64) {
	dst.granite.InternalAppendFrom(&src.granite, offset, rx, ry, rz, scale)
	dst.moss.InternalAppendFrom(&src.moss, offset, rx, ry, rz, scale)
	dst.iron.InternalAppendFrom(&src.iron, offset, rx, ry, rz, scale)
	dst.bark.InternalAppendFrom(&src.bark, offset, rx, ry, rz, scale)
	dst.glow.InternalAppendFrom(&src.glow, offset, rx, ry, rz, scale)
	dst.earth.InternalAppendFrom(&src.earth, offset, rx, ry, rz, scale)
}

func graveSetBoundsY(bs *graveBuilderSet) (float64, float64) {
	minY := math.Inf(1)
	maxY := math.Inf(-1)
	for _, b := range []*graveMeshBuilder{&bs.granite, &bs.moss, &bs.iron, &bs.bark, &bs.glow, &bs.earth} {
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

// BuildGraveyard generates a deterministic procedural gothic graveyard prop or diorama
// aligned flush to y = 0 with clean UVs, unit normals, tangents, and PBR materials.
func BuildGraveyard(spec GraveyardSpec) (*sceneclothedit1.Scene, GraveyardStats, error) {
	norm, err := graveResolveSpec(spec)
	if err != nil {
		return nil, GraveyardStats{}, err
	}

	rng := graveNewRNG(norm.seed)
	var bs graveBuilderSet

	switch norm.preset {
	case GraveyardTypeHeadstone:
		graveBuildHeadstone(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, norm.weathered, rng)
	case GraveyardTypeObelisk:
		graveBuildObelisk(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, norm.weathered, rng)
	case GraveyardTypeCrypt:
		graveBuildCrypt(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, norm.weathered, rng)
	case GraveyardTypeIronFence:
		graveBuildIronFence(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, norm.weathered, rng)
	case GraveyardTypeCemeteryGate:
		graveBuildCemeteryGate(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, norm.weathered, rng)
	case GraveyardTypeStoneCoffin:
		graveBuildStoneCoffin(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, norm.weathered, rng)
	case GraveyardTypeDeadTree:
		graveBuildDeadTree(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, norm.weathered, rng)
	case GraveyardTypeCemeteryPlot:
		graveBuildCemeteryPlot(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, norm.weathered, rng)
	}

	sx := norm.width / norm.defDims.Width
	sy := norm.height / norm.defDims.Height
	sz := norm.depth / norm.defDims.Depth

	minY, _ := graveSetBoundsY(&bs)
	dy := 0.0
	if !math.IsInf(minY, 0) {
		dy = -minY * sy
	}

	builders := []*graveMeshBuilder{
		&bs.granite, &bs.moss, &bs.iron, &bs.bark, &bs.glow, &bs.earth,
	}
	for _, b := range builders {
		b.ScaleShift(sx, sy, sz, dy)
	}

	// Compute weathered PBR material palette.
	w := norm.weathered
	graniteCol := math3d.Vec4{
		X: float32(graveLerp(0.30, 0.24, w)),
		Y: float32(graveLerp(0.31, 0.27, w)),
		Z: float32(graveLerp(0.34, 0.24, w)),
		W: 1.0,
	}
	mossCol := math3d.Vec4{
		X: float32(graveLerp(0.50, 0.32, w)),
		Y: float32(graveLerp(0.49, 0.42, w)),
		Z: float32(graveLerp(0.45, 0.29, w)),
		W: 1.0,
	}
	ironCol := math3d.Vec4{
		X: float32(graveLerp(0.11, 0.16, w)),
		Y: float32(graveLerp(0.12, 0.13, w)),
		Z: float32(graveLerp(0.14, 0.11, w)),
		W: 1.0,
	}
	barkCol := math3d.Vec4{
		X: float32(graveLerp(0.16, 0.13, w)),
		Y: float32(graveLerp(0.13, 0.13, w)),
		Z: float32(graveLerp(0.11, 0.10, w)),
		W: 1.0,
	}
	glowCol := math3d.Vec4{X: 1.0, Y: 0.78, Z: 0.36, W: 1.0}
	earthCol := math3d.Vec4{
		X: float32(graveLerp(0.16, 0.12, w)),
		Y: float32(graveLerp(0.14, 0.14, w)),
		Z: float32(graveLerp(0.12, 0.10, w)),
		W: 1.0,
	}

	type graveSlot struct {
		name      string
		builder   *graveMeshBuilder
		color     math3d.Vec4
		roughness float32
		metallic  float32
		emissive  math3d.Vec3
	}

	slots := []graveSlot{
		{
			name:      "weathered_granite",
			builder:   &bs.granite,
			color:     graniteCol,
			roughness: float32(graveClamp(0.72+0.24*w, 0.4, 0.98)),
			metallic:  0.03,
		},
		{
			name:      "mossy_limestone",
			builder:   &bs.moss,
			color:     mossCol,
			roughness: float32(graveClamp(0.76+0.20*w, 0.4, 0.98)),
			metallic:  0.02,
		},
		{
			name:      "wrought_iron",
			builder:   &bs.iron,
			color:     ironCol,
			roughness: float32(graveClamp(0.32+0.34*w, 0.2, 0.85)),
			metallic:  float32(graveClamp(0.86-0.24*w, 0.4, 0.95)),
		},
		{
			name:      "dark_bark",
			builder:   &bs.bark,
			color:     barkCol,
			roughness: float32(graveClamp(0.88+0.08*w, 0.7, 0.98)),
			metallic:  0.0,
		},
		{
			name:      "lantern_glow",
			builder:   &bs.glow,
			color:     glowCol,
			roughness: 0.15,
			metallic:  0.02,
			emissive:  math3d.Vec3{X: 3.2, Y: 2.1, Z: 0.75},
		},
		{
			name:      "grave_earth",
			builder:   &bs.earth,
			color:     earthCol,
			roughness: 0.95,
			metallic:  0.0,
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
			return nil, GraveyardStats{}, fmt.Errorf("scene: graveyard %s %s tangents: %w", norm.preset, sl.name, err)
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
		return nil, GraveyardStats{}, fmt.Errorf("scene: graveyard %q produced no geometry", norm.preset)
	}

	nodeName := "graveyard_" + strings.ReplaceAll(norm.preset, "-", "_")
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, GraveyardStats{}, err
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
	stats := GraveyardStats{
		Type:        norm.preset,
		Width:       scenescatter.Round6(norm.width),
		Depth:       scenescatter.Round6(norm.depth),
		Height:      scenescatter.Round6(norm.height),
		Weathered:   scenescatter.Round6(norm.weathered),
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

// graveBuildHeadstone builds an arched/beveled granite tombstone with stepped plinth,
// carved cross/crest recess, and slight organic weathering tilt.
func graveBuildHeadstone(bs *graveBuilderSet, w, d, h, weathered float64, rng *graveRNG) {
	plinthH1 := h * 0.08
	plinthH2 := h * 0.06
	slabBaseY := plinthH1 + plinthH2

	// Stepped granite plinth.
	bs.granite.AddTaperedBox(0, 0, 0, plinthH1, w*1.04, d*1.06, w*0.98, d*0.98)
	bs.moss.AddTaperedBox(0, 0, plinthH1, slabBaseY, w*0.92, d*0.86, w*0.86, d*0.78)

	// Main arched tombstone slab built from an arched 2D profile extruded along Z.
	slabW := w * 0.78
	slabD := d * 0.44
	archBaseY := slabBaseY + (h-slabBaseY)*0.56
	archR := slabW * 0.5
	archTopY := h
	archSegs := 12

	poly := make([][2]float64, 0, archSegs+3)
	poly = append(poly, [2]float64{-slabW * 0.5, slabBaseY})
	poly = append(poly, [2]float64{slabW * 0.5, slabBaseY})
	for i := 0; i <= archSegs; i++ {
		t := float64(i) / float64(archSegs)
		ang := math.Pi * t
		x := math.Cos(ang) * archR
		// Gothic pointed arch blend.
		yCurve := math.Sin(ang)
		yPoint := 1.0 - math.Abs(2.0*t-1.0)
		y := archBaseY + (archTopY-archBaseY)*(0.68*yCurve+0.32*yPoint)
		poly = append(poly, [2]float64{x, y})
	}
	bs.granite.addExtrudedProfileZ(poly, -slabD*0.5, slabD*0.5)

	// Beveled trim lip around the face (mossy limestone).
	trimPoly := make([][2]float64, len(poly))
	for i, pt := range poly {
		trimPoly[i] = [2]float64{pt[0] * 0.88, slabBaseY + (pt[1]-slabBaseY)*0.91}
	}
	bs.moss.addExtrudedProfileZ(trimPoly, slabD*0.44, slabD*0.54)

	// Carved relief cross & crest bars on the front face.
	crossCY := slabBaseY + (h-slabBaseY)*0.54
	crossH := (h - slabBaseY) * 0.34
	crossW := slabW * 0.42
	barT := slabW * 0.085
	frontZ := slabD * 0.56
	bs.granite.AddBox(-barT*0.5, crossCY-crossH*0.55, frontZ-0.01, barT*0.5, crossCY+crossH*0.45, frontZ+0.025)
	bs.granite.AddBox(-crossW*0.5, crossCY+crossH*0.04, frontZ-0.01, crossW*0.5, crossCY+crossH*0.04+barT, frontZ+0.025)

	// Carved epitaph lines below the cross.
	for i := range 3 {
		ly := slabBaseY + (h-slabBaseY)*(0.14+float64(i)*0.065)
		lw := slabW * (0.48 - float64(i%2)*0.10)
		bs.granite.AddBox(-lw*0.5, ly, frontZ-0.005, lw*0.5, ly+0.016, frontZ+0.014)
	}

	// Weathering lichen/moss patches along the arch shoulder and plinth.
	if weathered > 0.2 {
		patchCount := 2 + int(weathered*3.0)
		for i := range patchCount {
			px := rng.Signed(slabW * 0.36)
			py := slabBaseY + rng.RangeF(0.02, 0.16)
			bs.moss.AddOrientedBox(
				[3]float64{px, py, slabD * 0.54},
				rng.RangeF(0.06, 0.14), rng.RangeF(0.03, 0.07), 0.03,
				0, 0, rng.Signed(0.2),
			)
			_ = i
		}
	}

	// Organic tilt scaled by weathering.
	tiltMax := 0.14 * weathered
	tiltX := rng.Signed(tiltMax * 0.7)
	tiltZ := rng.Signed(tiltMax)
	if math.Abs(tiltX) > 1e-4 || math.Abs(tiltZ) > 1e-4 {
		pivot := [3]float64{0, 0, 0}
		bs.granite.transformAll(pivot, tiltX, 0, tiltZ, [3]float64{})
		bs.moss.transformAll(pivot, tiltX, 0, tiltZ, [3]float64{})
	}
}

// graveBuildObelisk builds a tall tapered stone memorial obelisk on a multi-tiered
// stepped pedestal with a pyramidal cap.
func graveBuildObelisk(bs *graveBuilderSet, w, d, h, weathered float64, rng *graveRNG) {
	t1 := h * 0.07
	t2 := h * 0.13
	t3 := h * 0.20
	shaftTop := h * 0.84

	// Three-tiered stepped pedestal.
	bs.granite.AddTaperedBox(0, 0, 0, t1, w, d, w*0.95, d*0.95)
	bs.moss.AddTaperedBox(0, 0, t1, t2, w*0.82, d*0.82, w*0.76, d*0.76)
	bs.granite.AddTaperedBox(0, 0, t2, t3, w*0.64, d*0.64, w*0.58, d*0.58)
	// Cornice collar below shaft.
	bs.moss.AddBox(-w*0.33, t3-h*0.015, -d*0.33, w*0.33, t3+h*0.015, d*0.33)

	// Tapered obelisk shaft.
	shaftBaseW := w * 0.46
	shaftBaseD := d * 0.46
	shaftTopW := w * 0.25
	shaftTopD := d * 0.25
	bs.granite.AddTaperedBox(0, 0, t3, shaftTop, shaftBaseW, shaftBaseD, shaftTopW, shaftTopD)

	// Carved vertical panel ribs on all four faces.
	midY := 0.5 * (t3 + shaftTop)
	panelH := (shaftTop - t3) * 0.68
	panelW := shaftTopW * 0.42
	offX := 0.5 * (shaftBaseW + shaftTopW) * 0.5
	offZ := 0.5 * (shaftBaseD + shaftTopD) * 0.5
	bs.moss.AddBox(-panelW*0.5, midY-panelH*0.5, offZ-0.015, panelW*0.5, midY+panelH*0.5, offZ+0.02)
	bs.moss.AddBox(-panelW*0.5, midY-panelH*0.5, -offZ-0.02, panelW*0.5, midY+panelH*0.5, -offZ+0.015)
	bs.moss.AddBox(offX-0.015, midY-panelH*0.5, -panelW*0.5, offX+0.02, midY+panelH*0.5, panelW*0.5)
	bs.moss.AddBox(-offX-0.02, midY-panelH*0.5, -panelW*0.5, -offX+0.015, midY+panelH*0.5, panelW*0.5)

	// Collar molding and pyramidal cap (pyramidion).
	bs.moss.AddTaperedBox(0, 0, shaftTop-h*0.015, shaftTop+h*0.01, shaftTopW*1.12, shaftTopD*1.12, shaftTopW*1.04, shaftTopD*1.04)
	bs.granite.AddPyramid(0, 0, shaftTop+h*0.01, h, shaftTopW, shaftTopD)

	// Subtle weathering tilt.
	tilt := 0.045 * weathered
	if tilt > 1e-4 {
		tx := rng.Signed(tilt)
		tz := rng.Signed(tilt)
		bs.granite.transformAll([3]float64{0, 0, 0}, tx, 0, tz, [3]float64{})
		bs.moss.transformAll([3]float64{0, 0, 0}, tx, 0, tz, [3]float64{})
	}
}

// graveBuildCrypt builds a vaulted gothic stone mausoleum with gabled roof,
// recessed arched doorway, iron-barred gate, cornice, and corner pilasters.
func graveBuildCrypt(bs *graveBuilderSet, w, d, h, weathered float64, rng *graveRNG) {
	podiumH := h * 0.08
	eaveY := h * 0.66
	wallW := w * 0.86
	wallD := d * 0.84
	wallT := w * 0.09

	// Foundation podium & front entry steps.
	bs.granite.AddTaperedBox(0, 0, 0, podiumH, w, d, w*0.96, d*0.96)
	bs.moss.AddBox(-w*0.26, 0, d*0.44, w*0.26, podiumH*0.55, d*0.56)
	bs.moss.AddBox(-w*0.22, podiumH*0.55, d*0.40, w*0.22, podiumH, d*0.50)

	// Side walls and back wall.
	bs.granite.AddBox(-wallW*0.5, podiumH, -wallD*0.5, -wallW*0.5+wallT, eaveY, wallD*0.5)
	bs.granite.AddBox(wallW*0.5-wallT, podiumH, -wallD*0.5, wallW*0.5, eaveY, wallD*0.5)
	bs.granite.AddBox(-wallW*0.5, podiumH, -wallD*0.5, wallW*0.5, eaveY, -wallD*0.5+wallT)

	// Dark interior backing behind doorway so the crypt looks enclosed.
	bs.earth.AddBox(-wallW*0.36, podiumH, wallD*0.22, wallW*0.36, eaveY*0.92, wallD*0.26)

	// Front facade left & right piers flanking recessed arched doorway.
	doorW := wallW * 0.38
	doorH := (eaveY - podiumH) * 0.72
	doorTopY := podiumH + doorH
	frontZ1 := wallD * 0.5
	frontZ0 := frontZ1 - wallT*1.35

	bs.granite.AddBox(-wallW*0.5, podiumH, frontZ0, -doorW*0.5, eaveY, frontZ1)
	bs.granite.AddBox(doorW*0.5, podiumH, frontZ0, wallW*0.5, eaveY, frontZ1)
	bs.granite.AddBox(-doorW*0.5, doorTopY, frontZ0, doorW*0.5, eaveY, frontZ1)

	// Recessed gothic arch surround (mossy limestone).
	archSegs := 10
	archR := doorW * 0.5
	archSpringY := podiumH + doorH*0.66
	for i := range archSegs {
		t0 := float64(i) / float64(archSegs)
		t1 := float64(i+1) / float64(archSegs)
		a0, a1 := math.Pi*t0, math.Pi*t1
		p0 := [3]float64{math.Cos(a0) * archR, archSpringY + math.Sin(a0)*(doorTopY-archSpringY), frontZ1 + 0.02}
		p1 := [3]float64{math.Cos(a1) * archR, archSpringY + math.Sin(a1)*(doorTopY-archSpringY), frontZ1 + 0.02}
		bs.moss.AddCylinderBetween(p0, p1, wallT*0.28, wallT*0.28, 6)
	}
	// Doorway jamb columns.
	bs.moss.AddBox(-doorW*0.5-0.08, podiumH, frontZ0-0.02, -doorW*0.5+0.02, archSpringY, frontZ1+0.04)
	bs.moss.AddBox(doorW*0.5-0.02, podiumH, frontZ0-0.02, doorW*0.5+0.08, archSpringY, frontZ1+0.04)

	// Wrought-iron barred gate inside the doorway recess.
	gateZ := frontZ0 + wallT*0.45
	barCount := 7
	for i := range barCount {
		frac := -0.44 + 0.88*float64(i)/float64(barCount-1)
		bx := frac * doorW
		// Follow arch height at top.
		nx := graveClamp(bx/archR, -0.98, 0.98)
		barTop := archSpringY + math.Sqrt(max(0, 1-nx*nx))*(doorTopY-archSpringY) - 0.04
		bs.iron.AddCylinderBetween([3]float64{bx, podiumH + 0.02, gateZ}, [3]float64{bx, barTop, gateZ}, 0.022, 0.022, 6)
	}
	// Horizontal gate rails.
	for _, rf := range []float64{0.18, 0.52, 0.82} {
		ry := podiumH + (archSpringY-podiumH)*rf
		bs.iron.AddBox(-doorW*0.48, ry-0.025, gateZ-0.025, doorW*0.48, ry+0.025, gateZ+0.025)
	}

	// Corner pilasters with bases and capitals.
	pilW := wallT * 1.15
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			px := sx * (wallW*0.5 + pilW*0.18)
			pz := sz * (wallD*0.5 + pilW*0.18)
			bs.moss.AddBox(px-pilW*0.58, podiumH, pz-pilW*0.58, px+pilW*0.58, podiumH+0.18, pz+pilW*0.58)
			bs.moss.AddBox(px-pilW*0.46, podiumH+0.18, pz-pilW*0.46, px+pilW*0.46, eaveY-0.14, pz+pilW*0.46)
			bs.moss.AddBox(px-pilW*0.62, eaveY-0.14, pz-pilW*0.62, px+pilW*0.62, eaveY+0.04, pz+pilW*0.62)
		}
	}

	// Eaves cornice molding around perimeter.
	bs.moss.AddBox(-wallW*0.56, eaveY-0.04, -wallD*0.55, wallW*0.56, eaveY+0.12, wallD*0.55)

	// Gabled gothic roof (triangular gable profile extruded along Z).
	roofBaseY := eaveY + 0.08
	roofPeakY := h * 0.93
	roofW := wallW * 1.12
	roofD := wallD * 1.08
	gablePoly := [][2]float64{
		{-roofW * 0.5, roofBaseY},
		{roofW * 0.5, roofBaseY},
		{0, roofPeakY},
	}
	bs.granite.addExtrudedProfileZ(gablePoly, -roofD*0.5, roofD*0.5)

	// Ridge beam and gable coping trim.
	bs.moss.AddBox(-0.10, roofPeakY-0.06, -roofD*0.52, 0.10, roofPeakY+0.08, roofD*0.52)

	// Stone cross finial atop the front gable peak.
	crossZ := roofD * 0.44
	crossBase := roofPeakY + 0.02
	crossTop := h
	crossMid := crossBase + (crossTop-crossBase)*0.64
	bs.moss.AddBox(-0.045, crossBase, crossZ-0.045, 0.045, crossTop, crossZ+0.045)
	bs.moss.AddBox(-0.18, crossMid-0.04, crossZ-0.045, 0.18, crossMid+0.04, crossZ+0.045)

	// Moss accents along roof eaves when weathered.
	if weathered > 0.25 {
		for i := range 4 {
			mz := rng.RangeF(-wallD*0.4, wallD*0.4)
			side := -1.0
			if i%2 == 1 {
				side = 1.0
			}
			bs.moss.AddOrientedBox(
				[3]float64{side * wallW * 0.53, eaveY + 0.11, mz},
				0.14, 0.06, rng.RangeF(0.25, 0.55),
				0, 0, rng.Signed(0.1),
			)
		}
	}
}

// graveBuildIronFence builds a modular wrought-iron cemetery fence section with stone base curb,
// spear-tipped pickets, horizontal rails, and an ornate end stone pillar.
func graveBuildIronFence(bs *graveBuilderSet, w, d, h, weathered float64, rng *graveRNG) {
	curbH := h * 0.14
	pillarW := min(d*1.05, w*0.18)
	pillarX := -w*0.5 + pillarW*0.5
	pillarTop := h * 0.90

	// Stone base curb spanning the full section width.
	bs.granite.AddTaperedBox(0, 0, 0, curbH*0.75, w, d*0.86, w, d*0.76)
	bs.moss.AddBox(-w*0.5, curbH*0.75, -d*0.40, w*0.5, curbH, d*0.40)

	// Ornate end stone pillar on the left (-X) end.
	bs.granite.AddTaperedBox(pillarX, 0, 0, curbH*1.3, pillarW*1.16, pillarW*1.16, pillarW*1.04, pillarW*1.04)
	bs.granite.AddBox(pillarX-pillarW*0.46, curbH*1.3, -pillarW*0.46, pillarX+pillarW*0.46, pillarTop-0.12, pillarW*0.46)
	bs.moss.AddBox(pillarX-pillarW*0.58, pillarTop-0.12, -pillarW*0.58, pillarX+pillarW*0.58, pillarTop, pillarW*0.58)
	bs.moss.AddPyramid(pillarX, 0, pillarTop, h, pillarW*0.92, pillarW*0.92)

	// Iron section spans from pillar inner edge to +w/2.
	spanStart := pillarX + pillarW*0.48
	spanEnd := w * 0.5
	spanLen := spanEnd - spanStart
	railLo := curbH + (h-curbH)*0.12
	railMid := curbH + (h-curbH)*0.72
	railHi := curbH + (h-curbH)*0.84

	// Horizontal wrought-iron rails.
	for _, ry := range []float64{railLo, railMid, railHi} {
		bs.iron.AddBox(spanStart, ry-0.022, -0.024, spanEnd, ry+0.022, 0.024)
	}

	// End iron stile post on the right (+X) edge for clean modular snapping.
	bs.iron.AddBox(spanEnd-0.04, curbH, -0.032, spanEnd, railHi+0.08, 0.032)

	// Spear-tipped vertical pickets.
	picketCount := max(6, int(math.Round(spanLen/0.16)))
	for i := 1; i < picketCount; i++ {
		px := spanStart + spanLen*float64(i)/float64(picketCount)
		topY := railHi + (h-railHi)*0.68
		if i%2 == 0 {
			topY = railHi + (h-railHi)*0.92
		}
		bendX := rng.Signed(0.035 * weathered)
		bendZ := rng.Signed(0.045 * weathered)
		bot := [3]float64{px, curbH, 0}
		tipBase := [3]float64{px + bendX, topY - 0.11, bendZ}
		tip := [3]float64{px + bendX*1.15, topY, bendZ * 1.15}
		bs.iron.AddCylinderBetween(bot, tipBase, 0.015, 0.014, 6)
		// Spearhead finial.
		bs.iron.AddCylinderBetween(tipBase, tip, 0.032, 0.002, 4)
	}

	// Decorative iron diamond rings between middle and upper rails.
	ringStep := 2
	for i := 1; i < picketCount-1; i += ringStep {
		cx := spanStart + spanLen*(float64(i)+0.5)/float64(picketCount)
		cy := 0.5 * (railMid + railHi)
		r := (railHi - railMid) * 0.40
		bs.iron.AddCylinderBetween([3]float64{cx - r, cy, 0}, [3]float64{cx, cy + r, 0}, 0.011, 0.011, 5)
		bs.iron.AddCylinderBetween([3]float64{cx, cy + r, 0}, [3]float64{cx + r, cy, 0}, 0.011, 0.011, 5)
		bs.iron.AddCylinderBetween([3]float64{cx + r, cy, 0}, [3]float64{cx, cy - r, 0}, 0.011, 0.011, 5)
		bs.iron.AddCylinderBetween([3]float64{cx, cy - r, 0}, [3]float64{cx - r, cy, 0}, 0.011, 0.011, 5)
	}
}

// graveBuildCemeteryGate builds a grand arched wrought-iron entrance archway flanked by
// tall capped stone gateposts and hanging glowing lanterns.
func graveBuildCemeteryGate(bs *graveBuilderSet, w, d, h, weathered float64, rng *graveRNG) {
	postW := min(d*0.92, w*0.18)
	postH := h * 0.72
	postX := w*0.5 - postW*0.5
	innerSpan := w - 2.0*postW

	// Left and right tall capped stone gateposts.
	for _, side := range []float64{-1, 1} {
		px := side * postX
		// Stepped plinth.
		bs.granite.AddTaperedBox(px, 0, 0, postH*0.12, postW*1.22, postW*1.22, postW*1.08, postW*1.08)
		// Main shaft.
		bs.granite.AddBox(px-postW*0.48, postH*0.12, -postW*0.48, px+postW*0.48, postH*0.88, postW*0.48)
		// Recessed panel accent.
		bs.moss.AddBox(px-postW*0.30, postH*0.24, postW*0.45, px+postW*0.30, postH*0.76, postW*0.51)
		bs.moss.AddBox(px-postW*0.30, postH*0.24, -postW*0.51, px+postW*0.30, postH*0.76, -postW*0.45)
		// Overhanging cornice cap and pyramidal finial.
		bs.moss.AddBox(px-postW*0.60, postH*0.88, -postW*0.60, px+postW*0.60, postH*0.96, postW*0.60)
		bs.granite.AddPyramid(px, 0, postH*0.96, postH*1.12, postW*0.92, postW*0.92)

		// Hanging wrought-iron lantern bracket on front-inner side of each gatepost.
		brY := postH * 0.74
		anchor := [3]float64{px - side*postW*0.42, brY, postW * 0.42}
		armEnd := [3]float64{px - side*(postW*0.42+0.30), brY + 0.08, postW*0.42 + 0.14}
		braceBot := [3]float64{px - side*postW*0.42, brY - 0.24, postW * 0.42}
		bs.iron.AddCylinderBetween(anchor, armEnd, 0.020, 0.016, 6)
		bs.iron.AddCylinderBetween(braceBot, armEnd, 0.014, 0.014, 6)

		// Chain + lantern cage + glowing core.
		lanTop := [3]float64{armEnd[0], armEnd[1] - 0.14, armEnd[2]}
		bs.iron.AddCylinderBetween(armEnd, lanTop, 0.010, 0.010, 5)
		graveAddLantern(bs, lanTop, 0.28)
	}

	// Grand double-rib wrought-iron archway spanning between the gateposts.
	archSpringY := postH * 0.80
	archRise := h*0.92 - archSpringY
	archHalfW := innerSpan*0.5 + postW*0.12
	archSegs := 16
	for i := range archSegs {
		t0 := float64(i) / float64(archSegs)
		t1 := float64(i+1) / float64(archSegs)
		a0, a1 := math.Pi*t0, math.Pi*t1
		x0, y0 := math.Cos(a0)*archHalfW, archSpringY+math.Sin(a0)*archRise
		x1, y1 := math.Cos(a1)*archHalfW, archSpringY+math.Sin(a1)*archRise
		// Lower arch rib.
		bs.iron.AddCylinderBetween([3]float64{x0, y0, 0}, [3]float64{x1, y1, 0}, 0.030, 0.030, 6)
		// Upper arch rib.
		u0 := [3]float64{x0, y0 + 0.22, 0}
		u1 := [3]float64{x1, y1 + 0.22, 0}
		bs.iron.AddCylinderBetween(u0, u1, 0.026, 0.026, 6)
		// Lattice strut between ribs.
		bs.iron.AddCylinderBetween([3]float64{x0, y0, 0}, u0, 0.014, 0.014, 5)
	}

	// Gothic cross finial at the archway apex.
	apexY := archSpringY + archRise + 0.22
	bs.iron.AddCylinderBetween([3]float64{0, apexY - 0.04, 0}, [3]float64{0, h, 0}, 0.022, 0.018, 6)
	bs.iron.AddCylinderBetween([3]float64{-0.18, apexY + (h-apexY)*0.62, 0}, [3]float64{0.18, apexY + (h-apexY)*0.62, 0}, 0.018, 0.018, 6)

	// Two ajar wrought-iron gate leaves hinged at the inner faces of the gateposts.
	leafW := innerSpan * 0.48
	leafH := postH * 0.72
	for _, side := range []float64{-1, 1} {
		hingeX := side * (innerSpan * 0.5)
		swing := side * (0.20 + 0.25*weathered + rng.Signed(0.08))
		var leaf graveMeshBuilder
		// Outer frame rails.
		leaf.AddBox(0, 0.14, -0.022, leafW, 0.20, 0.022)
		leaf.AddBox(0, leafH*0.52, -0.020, leafW, leafH*0.52+0.05, 0.020)
		leaf.AddBox(0, leafH-0.06, -0.022, leafW, leafH, 0.022)
		// Vertical hinge stile and latch stile.
		leaf.AddBox(0, 0.12, -0.026, 0.05, leafH+0.04, 0.026)
		leaf.AddBox(leafW-0.05, 0.12, -0.026, leafW, leafH+0.08, 0.026)
		// Pickets along the leaf.
		pCount := 6
		for pi := 1; pi < pCount; pi++ {
			px := leafW * float64(pi) / float64(pCount)
			pTop := leafH + 0.10 + 0.12*float64(pi)/float64(pCount)
			leaf.AddCylinderBetween([3]float64{px, 0.14, 0}, [3]float64{px, pTop - 0.09, 0}, 0.014, 0.013, 6)
			leaf.AddCylinderBetween([3]float64{px, pTop - 0.09, 0}, [3]float64{px, pTop, 0}, 0.028, 0.002, 4)
		}
		// Mirror X for right leaf so hinge sits at x=0 and leaf extends inward.
		if side > 0 {
			for i := range leaf.Pos {
				leaf.Pos[i].X = -leaf.Pos[i].X
				leaf.Nrm[i].X = -leaf.Nrm[i].X
			}
			// Flip triangle winding after mirror.
			for i := 0; i < len(leaf.Idx); i += 3 {
				leaf.Idx[i+1], leaf.Idx[i+2] = leaf.Idx[i+2], leaf.Idx[i+1]
			}
		}
		bs.iron.InternalAppendFrom(&leaf, [3]float64{hingeX, 0, 0}, 0, swing, 0, 1.0)
	}
}

// graveAddLantern adds a hanging gothic wrought-iron lantern suspended downward from topPos.
func graveAddLantern(bs *graveBuilderSet, topPos [3]float64, size float64) {
	capH := size * 0.24
	bodyH := size * 0.56
	botH := size * 0.20
	rTop := size * 0.34
	rBot := size * 0.24

	y0 := topPos[1]
	y1 := y0 - capH
	y2 := y1 - bodyH
	y3 := y2 - botH

	// Iron roof pyramid cap.
	bs.iron.AddPyramid(topPos[0], topPos[2], y1, y0, rTop*2.1, rTop*2.1)
	// Four corner cage ribs.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			pTop := [3]float64{topPos[0] + sx*rTop*0.85, y1, topPos[2] + sz*rTop*0.85}
			pBot := [3]float64{topPos[0] + sx*rBot*0.85, y2, topPos[2] + sz*rBot*0.85}
			bs.iron.AddCylinderBetween(pTop, pBot, 0.012, 0.011, 5)
		}
	}
	// Bottom iron base cup.
	bs.iron.AddTaperedBox(topPos[0], topPos[2], y3, y2, rBot*0.7, rBot*0.7, rBot*1.8, rBot*1.8)
	// Warm glowing glass core inside the cage.
	bs.glow.AddTaperedBox(topPos[0], topPos[2], y2+0.02, y1-0.02, rBot*1.35, rBot*1.35, rTop*1.35, rTop*1.35)
}

// graveBuildStoneCoffin builds a carved gothic sarcophagus / stone tomb chest with
// sloped lid, raised cross/ridge molding, and base plinth.
func graveBuildStoneCoffin(bs *graveBuilderSet, w, d, h, weathered float64, rng *graveRNG) {
	plinthH := h * 0.16
	bodyTop := h * 0.72
	lidEaveY := h * 0.78
	lidRidgeY := h * 0.96

	// Stepped base plinth.
	bs.granite.AddTaperedBox(0, 0, 0, plinthH, w, d, w*0.94, d*0.96)

	// Tomb chest body (slightly tapered outward toward top like a gothic sarcophagus).
	bodyW0, bodyD0 := w*0.78, d*0.86
	bodyW1, bodyD1 := w*0.86, d*0.90
	bs.granite.AddTaperedBox(0, 0, plinthH, bodyTop, bodyW0, bodyD0, bodyW1, bodyD1)

	// Carved side panels and corner colonnettes in mossy limestone.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			cx := sx * bodyW1 * 0.48
			cz := sz * bodyD1 * 0.48
			bs.moss.AddCylinderBetween([3]float64{cx, plinthH, cz}, [3]float64{cx, bodyTop, cz}, 0.055, 0.060, 8)
		}
	}
	// Recessed panel frames along the long sides.
	for i := range 3 {
		pz := (-0.28 + 0.28*float64(i)) * bodyD1
		bs.moss.AddBox(-bodyW1*0.51, plinthH+0.08, pz-0.22, -bodyW1*0.46, bodyTop-0.08, pz+0.22)
		bs.moss.AddBox(bodyW1*0.46, plinthH+0.08, pz-0.22, bodyW1*0.51, bodyTop-0.08, pz+0.22)
	}

	// Sloped gothic sarcophagus lid (slightly shifted when heavily weathered).
	var lid graveBuilderSet
	lidW := w * 0.96
	lidD := d * 0.96
	lid.moss.AddBox(-lidW*0.5, bodyTop, -lidD*0.5, lidW*0.5, lidEaveY, lidD*0.5)
	lid.granite.AddTaperedBox(0, 0, lidEaveY, lidRidgeY, lidW*0.94, lidD*0.94, lidW*0.24, lidD*0.74)

	// Raised ridge molding and carved gothic cross atop the lid.
	crossH := h - lidRidgeY
	bs.moss.AddBox(-0.055, lidRidgeY-0.01, -lidD*0.36, 0.055, lidRidgeY+crossH, lidD*0.36)
	bs.moss.AddBox(-lidW*0.30, lidRidgeY-0.01, lidD*0.10-0.055, lidW*0.30, lidRidgeY+crossH, lidD*0.10+0.055)

	shiftYaw := 0.0
	shiftX := 0.0
	if weathered > 0.35 {
		shiftYaw = rng.Signed(0.08 * (weathered - 0.35))
		shiftX = rng.Signed(0.05 * (weathered - 0.35))
	}
	graveAppendSet(bs, &lid, [3]float64{shiftX, 0, 0}, 0, shiftYaw, 0, 1.0)
}

// graveBuildDeadTree builds a gnarled bare twisted cemetery tree with split trunk,
// reaching skeletal branches, and exposed surface roots.
func graveBuildDeadTree(bs *graveBuilderSet, w, d, h, weathered float64, rng *graveRNG) {
	baseR := min(w, d) * 0.105

	// Exposed surface roots spreading outward along y = 0.
	rootCount := 6
	for i := range rootCount {
		ang := 2.0*math.Pi*float64(i)/float64(rootCount) + rng.Signed(0.28)
		rLen := min(w, d) * rng.RangeF(0.28, 0.44)
		ca, sa := math.Cos(ang), math.Sin(ang)
		p0 := [3]float64{ca * baseR * 0.45, h * 0.08, sa * baseR * 0.45}
		p1 := [3]float64{ca * rLen * 0.55, h * 0.045, sa * rLen * 0.55}
		p2 := [3]float64{ca * rLen, 0.01, sa * rLen}
		bs.bark.AddCylinderBetween(p0, p1, baseR*0.52, baseR*0.30, 6)
		bs.bark.AddCylinderBetween(p1, p2, baseR*0.30, baseR*0.09, 6)
	}

	// Twisted lower trunk in 4 gnarled segments.
	trunkSegs := 4
	trunkTopY := h * 0.44
	cur := [3]float64{0, 0, 0}
	curR := baseR * 1.15
	for i := range trunkSegs {
		t := float64(i+1) / float64(trunkSegs)
		next := [3]float64{
			cur[0] + rng.Signed(0.14*(0.5+weathered)),
			trunkTopY * t,
			cur[2] + rng.Signed(0.14*(0.5+weathered)),
		}
		nextR := graveLerp(baseR*1.15, baseR*0.62, t)
		bs.bark.AddCylinderBetween(cur, next, curR, nextR, 8)
		cur = next
		curR = nextR
	}

	// Recursive skeletal branches splitting from the trunk crown.
	primaryCount := 4
	for i := range primaryCount {
		ang := 2.0*math.Pi*float64(i)/float64(primaryCount) + rng.Signed(0.35)
		elev := rng.RangeF(0.55, 0.95)
		dir := graveVecNorm([3]float64{
			math.Cos(ang) * math.Cos(elev),
			math.Sin(elev),
			math.Sin(ang) * math.Cos(elev),
		})
		bLen := h * rng.RangeF(0.26, 0.36)
		graveAddDeadBranch(&bs.bark, cur, dir, bLen, curR*0.72, 2, weathered, rng)
	}

	// Mossy base stones nestled between roots when weathered.
	if weathered > 0.25 {
		for i := range 3 {
			ang := 2.0*math.Pi*float64(i)/3.0 + rng.Signed(0.4)
			dist := baseR * rng.RangeF(1.4, 2.3)
			bs.moss.AddOrientedBox(
				[3]float64{math.Cos(ang) * dist, 0.07, math.Sin(ang) * dist},
				rng.RangeF(0.18, 0.30), rng.RangeF(0.10, 0.16), rng.RangeF(0.16, 0.26),
				rng.Signed(0.12), ang, rng.Signed(0.12),
			)
		}
	}
}

func graveAddDeadBranch(b *graveMeshBuilder, start, dir [3]float64, length, radius float64, depth int, weathered float64, rng *graveRNG) {
	midDir := graveVecNorm(graveVecAdd(dir, [3]float64{
		rng.Signed(0.25),
		rng.RangeF(-0.08, 0.22),
		rng.Signed(0.25),
	}))
	mid := graveVecAdd(start, graveVecScale(midDir, length*0.52))
	endDir := graveVecNorm(graveVecAdd(midDir, [3]float64{
		rng.Signed(0.32),
		rng.RangeF(0.05, 0.30),
		rng.Signed(0.32),
	}))
	end := graveVecAdd(mid, graveVecScale(endDir, length*0.48))

	rMid := radius * 0.72
	rEnd := radius * 0.44
	if depth == 0 {
		rEnd = max(0.008, radius*0.18)
	}
	b.AddCylinderBetween(start, mid, radius, rMid, 6)
	b.AddCylinderBetween(mid, end, rMid, rEnd, 6)

	if depth <= 0 {
		return
	}
	subCount := 2 + rng.Intn(2)
	for i := range subCount {
		origin := end
		if i == 0 && depth == 2 {
			origin = mid
		}
		spread := 0.55 + 0.20*weathered
		subDir := graveVecNorm(graveVecAdd(endDir, [3]float64{
			rng.Signed(spread),
			rng.RangeF(0.10, 0.48),
			rng.Signed(spread),
		}))
		graveAddDeadBranch(b, origin, subDir, length*rng.RangeF(0.56, 0.74), rEnd*0.92, depth-1, weathered, rng)
	}
}

// graveBuildCemeteryPlot builds a complete miniature gothic graveyard diorama combining
// cobblestone/dirt ground, iron fence border, crypt, headstones, stone coffin, dead tree,
// and glowing lantern post.
func graveBuildCemeteryPlot(bs *graveBuilderSet, w, d, h, weathered float64, rng *graveRNG) {
	groundH := 0.16

	// Cobblestone / damp dirt ground slab and perimeter stone curb.
	bs.earth.AddBox(-w*0.5, 0, -d*0.5, w*0.5, groundH, d*0.5)
	bs.granite.AddBox(-w*0.52, 0, -d*0.52, w*0.52, groundH+0.04, -d*0.48)
	bs.granite.AddBox(-w*0.52, 0, d*0.48, -w*0.16, groundH+0.04, d*0.52)
	bs.granite.AddBox(w*0.16, 0, d*0.48, w*0.52, groundH+0.04, d*0.52)
	bs.granite.AddBox(-w*0.52, 0, -d*0.50, -w*0.48, groundH+0.04, d*0.50)
	bs.granite.AddBox(w*0.48, 0, -d*0.50, w*0.52, groundH+0.04, d*0.50)

	// Cobblestone stepping path leading from front entrance to crypt.
	for i := range 7 {
		pz := d*0.42 - float64(i)*(d*0.10)
		px := rng.Signed(0.08)
		bs.granite.AddOrientedBox(
			[3]float64{px, groundH + 0.015, pz},
			rng.RangeF(0.68, 0.92), 0.03, rng.RangeF(0.32, 0.44),
			0, rng.Signed(0.08), 0,
		)
	}

	// Perimeter iron fence sections along back and left/right sides.
	fenceH := min(1.35, h*0.34)
	backSegs := 3
	segW := (w * 0.96) / float64(backSegs)
	for i := range backSegs {
		var f graveBuilderSet
		graveBuildIronFence(&f, segW, 0.28, fenceH, weathered, rng)
		fx := -w*0.48 + segW*(float64(i)+0.5)
		graveAppendSet(bs, &f, [3]float64{fx, groundH, -d * 0.48}, 0, 0, 0, 1.0)
	}
	sideSegs := 3
	sideW := (d * 0.96) / float64(sideSegs)
	for i := range sideSegs {
		var fl, fr graveBuilderSet
		graveBuildIronFence(&fl, sideW, 0.28, fenceH, weathered, rng)
		graveBuildIronFence(&fr, sideW, 0.28, fenceH, weathered, rng)
		fz := -d*0.48 + sideW*(float64(i)+0.5)
		graveAppendSet(bs, &fl, [3]float64{-w * 0.48, groundH, fz}, 0, -math.Pi*0.5, 0, 1.0)
		graveAppendSet(bs, &fr, [3]float64{w * 0.48, groundH, fz}, 0, math.Pi*0.5, 0, 1.0)
	}

	// Miniature gothic crypt in back-center.
	var crypt graveBuilderSet
	graveBuildCrypt(&crypt, w*0.36, d*0.34, h*0.72, weathered, rng)
	graveAppendSet(bs, &crypt, [3]float64{0.20, groundH, -d * 0.20}, 0, 0, 0, 1.0)

	// Cluster of 3 weathered headstones on the left side with grave mounds.
	headstonePos := [][2]float64{
		{-w * 0.26, d * 0.04},
		{-w * 0.30, d * 0.24},
		{-w * 0.16, d * 0.28},
	}
	for _, hp := range headstonePos {
		var hs graveBuilderSet
		graveBuildHeadstone(&hs, 0.62, 0.30, rng.RangeF(0.95, 1.25), weathered, rng)
		graveAppendSet(bs, &hs, [3]float64{hp[0], groundH, hp[1]}, 0, rng.Signed(0.22), 0, 1.0)
		// Low earthen grave mound in front of each headstone.
		bs.earth.AddTaperedBox(hp[0], hp[1]+0.46, groundH, groundH+0.12, 0.56, 0.84, 0.38, 0.66)
	}

	// Carved stone coffin sarcophagus on the right side.
	var coffin graveBuilderSet
	graveBuildStoneCoffin(&coffin, 0.88, 1.75, 0.86, weathered, rng)
	graveAppendSet(bs, &coffin, [3]float64{w * 0.26, groundH, d * 0.14}, 0, -0.18, 0, 1.0)

	// Gnarled dead tree in the back-left corner.
	var tree graveBuilderSet
	graveBuildDeadTree(&tree, w*0.34, d*0.34, h*0.96, weathered, rng)
	graveAppendSet(bs, &tree, [3]float64{-w * 0.28, groundH, -d * 0.24}, 0, rng.RangeF(0, 2*math.Pi), 0, 1.0)

	// Wrought-iron glowing lantern post near the front-right path.
	postX, postZ := w*0.16, d*0.34
	postTopY := groundH + min(2.35, h*0.58)
	bs.granite.AddTaperedBox(postX, postZ, groundH, groundH+0.24, 0.28, 0.28, 0.20, 0.20)
	bs.iron.AddCylinderBetween([3]float64{postX, groundH + 0.24, postZ}, [3]float64{postX, postTopY, postZ}, 0.045, 0.032, 8)
	armEnd := [3]float64{postX - 0.36, postTopY + 0.06, postZ}
	bs.iron.AddCylinderBetween([3]float64{postX, postTopY, postZ}, armEnd, 0.022, 0.018, 6)
	bs.iron.AddCylinderBetween([3]float64{postX, postTopY - 0.28, postZ}, armEnd, 0.014, 0.014, 6)
	graveAddLantern(bs, [3]float64{armEnd[0], armEnd[1] - 0.06, armEnd[2]}, 0.30)
}

// BuildGraveyardSceneDoc builds an NSGo Game v4 SceneDoc showcasing the generated graveyard
// GLB asset under moonlit foggy gothic lighting with automatic hero camera framing.
func BuildGraveyardSceneDoc(glbRelPath string, stats GraveyardStats) *sceneformat.SceneDoc {
	cx := 0.5 * (stats.Bounds.Min[0] + stats.Bounds.Max[0])
	cy := 0.5 * (stats.Bounds.Min[1] + stats.Bounds.Max[1])
	cz := 0.5 * (stats.Bounds.Min[2] + stats.Bounds.Max[2])

	spanX := max(0.5, stats.Bounds.Max[0]-stats.Bounds.Min[0])
	spanY := max(0.5, stats.Bounds.Max[1]-stats.Bounds.Min[1])
	spanZ := max(0.5, stats.Bounds.Max[2]-stats.Bounds.Min[2])
	radius := 0.5 * math.Sqrt(spanX*spanX+spanY*spanY+spanZ*spanZ)
	dist := max(2.4, radius*2.75)

	az := 0.46 // ~26 deg front-right
	el := 0.28 // ~16 deg elevation
	camX := cx + dist*math.Sin(az)*math.Cos(el)
	camY := max(0.6, cy+dist*math.Sin(el))
	camZ := cz + dist*math.Cos(az)*math.Cos(el)
	camPitch, camYaw := graveLookAtEuler(camX, camY, camZ, cx, cy, cz)

	fov := float32(45)
	near := float32(0.05)
	far := float32(max(120.0, dist*12.0))

	ambInt := float32(0.28)
	iblInt := float32(0.36)
	expVal := float32(1.08)
	fogDensity := float32(scenescatter.Round6(0.024 + 0.026*stats.Weathered))
	fogMaxOp := float32(0.88)

	moonInt := float32(1.85)
	rimInt := float32(0.48)
	lanternInt := float32(2.4)

	modelID := "graveyard_" + strings.ReplaceAll(stats.Type, "-", "_")

	objects := []sceneformat.ObjectDoc{
		{
			ID:   "hero_cam",
			Name: "Hero Camera",
			X:    graveRoundF32(camX),
			Y:    graveRoundF32(camY),
			PosZ: graveRoundF32(camZ),
			RotX: graveRoundF32(camPitch),
			RotY: graveRoundF32(camYaw),
			Camera: &sceneformat.Camera3DDoc{
				FOV:     &fov,
				Near:    &near,
				Far:     &far,
				Current: true,
			},
		},
		{
			ID:   "moon_key",
			Name: "Moonlight Key",
			X:    graveRoundF32(cx - dist*0.8),
			Y:    graveRoundF32(cy + dist*1.2),
			PosZ: graveRoundF32(cz + dist*0.6),
			RotX: -0.72,
			RotY: -0.68,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     "#a8c4ff",
				Intensity: &moonInt,
				Shadows:   true,
			},
		},
		{
			ID:   "mist_rim",
			Name: "Mist Rim Fill",
			X:    graveRoundF32(cx + dist*0.9),
			Y:    graveRoundF32(cy + dist*0.5),
			PosZ: graveRoundF32(cz - dist*0.9),
			RotX: -0.35,
			RotY: 2.35,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     "#4b5d85",
				Intensity: &rimInt,
			},
		},
		{
			ID:   "lantern_fill",
			Name: "Lantern Warm Glow",
			X:    graveRoundF32(cx + spanX*0.32),
			Y:    graveRoundF32(max(1.2, spanY*0.55)),
			PosZ: graveRoundF32(cz + spanZ*0.42),
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightPoint,
				Color:     "#ffaa44",
				Intensity: &lanternInt,
				Range:     graveRoundF32(max(6.0, radius*3.0)),
			},
		},
		{
			ID:    modelID,
			Name:  "Graveyard " + stats.Type,
			Model: glbRelPath,
		},
	}

	return &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    "Gothic Graveyard - " + stats.Type,
		Environment: &sceneformat.EnvironmentDoc{
			Sky: &sceneformat.SkyDoc{
				Kind:    "gradient",
				Zenith:  "#080c18",
				Horizon: "#1a2438",
				Ground:  "#0b0e14",
			},
			AmbientColor:     "#3a4c6e",
			AmbientIntensity: &ambInt,
			IBLIntensity:     &iblInt,
			Fog: &sceneformat.FogDoc{
				Mode:          sceneformat.FogExp2,
				Color:         "#1c2638",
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

// BuildGraveyardSceneYAML builds, validates, and encodes the companion NSGo Game v4
// `.scene.yaml` for a generated gothic graveyard asset.
func BuildGraveyardSceneYAML(glbRelPath string, stats GraveyardStats) ([]byte, error) {
	doc := BuildGraveyardSceneDoc(glbRelPath, stats)
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate graveyard scene: %w", err)
	}
	raw, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode graveyard scene: %w", err)
	}
	return raw, nil
}

func graveLookAtEuler(cx, cy, cz, tx, ty, tz float64) (pitch, yaw float64) {
	dx, dy, dz := tx-cx, ty-cy, tz-cz
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist < 1e-9 {
		return 0, 0
	}
	ux, uy, uz := dx/dist, dy/dist, dz/dist
	pitch = math.Asin(graveClamp(uy, -1, 1))
	yaw = math.Atan2(-ux, -uz)
	return pitch, yaw
}

func graveRoundF32(v float64) float32 {
	r := math.Round(v*10000) / 10000
	if r == 0 {
		return 0
	}
	return float32(r)
}
