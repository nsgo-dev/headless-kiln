package authormeshdecimate

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// WorksiteKind identifies one of the procedural construction site prop presets.
type WorksiteKind string

// Supported procedural construction site, scaffolding, and heavy-machinery prop kinds.
const (
	WorksiteCraneBase     WorksiteKind = "crane-base"
	WorksiteCementMixer   WorksiteKind = "cement-mixer"
	WorksiteRebarPallet   WorksiteKind = "rebar-pallet"
	WorksiteTrafficCones  WorksiteKind = "traffic-cones"
	WorksitePortaCabin    WorksiteKind = "porta-cabin"
	WorksitePipeTrench    WorksiteKind = "pipe-trench"
	WorksiteScaffoldFrame WorksiteKind = "scaffold-frame"
	WorksiteYard          WorksiteKind = "worksite-yard"
)

// Defaults for procedural construction worksite asset generation.
const (
	DefaultWorksiteKind WorksiteKind = WorksiteCraneBase
	DefaultWorksiteSeed int64        = 1
)

// WorksiteKinds returns all 8 supported construction worksite prop kinds in canonical order.
func WorksiteKinds() []WorksiteKind {
	return []WorksiteKind{
		WorksiteCraneBase,
		WorksiteCementMixer,
		WorksiteRebarPallet,
		WorksiteTrafficCones,
		WorksitePortaCabin,
		WorksitePipeTrench,
		WorksiteScaffoldFrame,
		WorksiteYard,
	}
}

// WorksiteKindNames returns all supported worksite kind names as strings in canonical order.
func WorksiteKindNames() []string {
	kinds := WorksiteKinds()
	out := make([]string, len(kinds))
	for i, k := range kinds {
		out[i] = string(k)
	}
	return out
}

// WorksiteOptions configures procedural construction worksite prop generation.
// Generated assets rest flush on y = 0 with deterministic geometry, clean UVs,
// outward unit normals, tangents, and multi-material PBR slots.
type WorksiteOptions struct {
	Kind   WorksiteKind `json:"kind,omitempty"`
	Width  float64      `json:"width,omitempty"`
	Depth  float64      `json:"depth,omitempty"`
	Height float64      `json:"height,omitempty"`
	Seed   int64        `json:"seed,omitempty"`
}

// WorksiteReport summarizes a generated procedural construction worksite prop.
type WorksiteReport struct {
	Kind        WorksiteKind   `json:"kind"`
	Width       float64        `json:"width"`
	Depth       float64        `json:"depth"`
	Height      float64        `json:"height"`
	Seed        int64          `json:"seed"`
	Meshes      int            `json:"meshes"`
	Materials   []string       `json:"materials"`
	Vertices    int            `json:"vertices"`
	Triangles   int            `json:"triangles"`
	Bounds      scenecore4.Box `json:"bounds"`
	HasUVs      bool           `json:"hasUVs"`
	HasTangents bool           `json:"hasTangents"`
}

type wrksDims struct {
	width  float64
	depth  float64
	height float64
}

func wrksDefaultDims(kind WorksiteKind) (wrksDims, bool) {
	switch kind {
	case WorksiteCraneBase:
		return wrksDims{width: 4.8, depth: 4.8, height: 8.4}, true
	case WorksiteCementMixer:
		return wrksDims{width: 1.5, depth: 2.4, height: 1.75}, true
	case WorksiteRebarPallet:
		return wrksDims{width: 2.6, depth: 1.4, height: 0.95}, true
	case WorksiteTrafficCones:
		return wrksDims{width: 3.2, depth: 1.6, height: 1.15}, true
	case WorksitePortaCabin:
		return wrksDims{width: 6.2, depth: 3.0, height: 3.1}, true
	case WorksitePipeTrench:
		return wrksDims{width: 4.8, depth: 3.4, height: 1.65}, true
	case WorksiteScaffoldFrame:
		return wrksDims{width: 5.2, depth: 1.7, height: 5.4}, true
	case WorksiteYard:
		return wrksDims{width: 16.0, depth: 14.0, height: 8.6}, true
	default:
		return wrksDims{}, false
	}
}

type wrksResolvedOpts struct {
	kind    WorksiteKind
	width   float64
	depth   float64
	height  float64
	defDims wrksDims
	seed    int64
}

func wrksIsPosFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

func wrksResolveOptions(opts WorksiteOptions) (wrksResolvedOpts, error) {
	k := WorksiteKind(strings.ToLower(strings.TrimSpace(string(opts.Kind))))
	if k == "" {
		k = DefaultWorksiteKind
	}
	defs, ok := wrksDefaultDims(k)
	if !ok {
		return wrksResolvedOpts{}, fmt.Errorf("author: unsupported worksite kind %q (want one of: %s)", opts.Kind, strings.Join(WorksiteKindNames(), ", "))
	}

	w := opts.Width
	if w == 0 {
		w = defs.width
	} else if !wrksIsPosFinite(w) {
		return wrksResolvedOpts{}, fmt.Errorf("author: worksite width must be positive, got %v", opts.Width)
	}

	d := opts.Depth
	if d == 0 {
		d = defs.depth
	} else if !wrksIsPosFinite(d) {
		return wrksResolvedOpts{}, fmt.Errorf("author: worksite depth must be positive, got %v", opts.Depth)
	}

	h := opts.Height
	if h == 0 {
		h = defs.height
	} else if !wrksIsPosFinite(h) {
		return wrksResolvedOpts{}, fmt.Errorf("author: worksite height must be positive, got %v", opts.Height)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultWorksiteSeed
	}

	return wrksResolvedOpts{
		kind:    k,
		width:   w,
		depth:   d,
		height:  h,
		defDims: defs,
		seed:    seed,
	}, nil
}

// wrksRNG is a deterministic xorshift64* PRNG for construction prop variations.
type wrksRNG struct {
	state uint64
}

func wrksNewRNG(seed int64) *wrksRNG {
	s := uint64(seed) ^ 0x574f524b53495445
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	r := &wrksRNG{state: s}
	r.NextU64()
	r.NextU64()
	return r
}

func (r *wrksRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *wrksRNG) Unit() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *wrksRNG) RangeF(lo, hi float64) float64 {
	return lo + r.Unit()*(hi-lo)
}

// wrksMeshBuilder accumulates vertices and indices for one PBR material slot.
type wrksMeshBuilder struct {
	pos []math3d.Vec3
	nrm []math3d.Vec3
	uv  []math3d.Vec2
	idx []uint32
}

type wrksBuilderSet struct {
	yellowPaint wrksMeshBuilder
	galvSteel   wrksMeshBuilder
	plywood     wrksMeshBuilder
	concrete    wrksMeshBuilder
	safetyOrg   wrksMeshBuilder
	rustyRebar  wrksMeshBuilder
	reflectTape wrksMeshBuilder
	corrugated  wrksMeshBuilder
	rubber      wrksMeshBuilder
	glass       wrksMeshBuilder
}

func (bs *wrksBuilderSet) AllBuilders() []*wrksMeshBuilder {
	return []*wrksMeshBuilder{
		&bs.yellowPaint,
		&bs.galvSteel,
		&bs.plywood,
		&bs.concrete,
		&bs.safetyOrg,
		&bs.rustyRebar,
		&bs.reflectTape,
		&bs.corrugated,
		&bs.rubber,
		&bs.glass,
	}
}

func wrksVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func wrksVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func wrksVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func wrksVecDot(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func wrksVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func wrksVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func wrksVecNorm(a [3]float64) [3]float64 {
	l := wrksVecLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func wrksToVec3(v [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])}
}

func wrksRotEuler(p [3]float64, rx, ry, rz float64) [3]float64 {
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

func wrksPlanarUV(p, n [3]float64, scale float64) math3d.Vec2 {
	ax, ay, az := math.Abs(n[0]), math.Abs(n[1]), math.Abs(n[2])
	if ay >= ax && ay >= az {
		return math3d.Vec2{X: float32(p[0] * scale), Y: float32(p[2] * scale)}
	}
	if ax >= az {
		return math3d.Vec2{X: float32(p[2] * scale), Y: float32(p[1] * scale)}
	}
	return math3d.Vec2{X: float32(p[0] * scale), Y: float32(p[1] * scale)}
}

func (b *wrksMeshBuilder) AddTri(a, c, d [3]float64, uvScale float64) {
	ab := wrksVecSub(c, a)
	ac := wrksVecSub(d, a)
	cr := wrksVecCross(ab, ac)
	if wrksVecLen(cr) < 1e-12 {
		return
	}
	n := wrksVecNorm(cr)
	base := uint32(len(b.pos))
	nv := wrksToVec3(n)
	b.pos = append(b.pos, wrksToVec3(a), wrksToVec3(c), wrksToVec3(d))
	b.nrm = append(b.nrm, nv, nv, nv)
	b.uv = append(b.uv,
		wrksPlanarUV(a, n, uvScale),
		wrksPlanarUV(c, n, uvScale),
		wrksPlanarUV(d, n, uvScale),
	)
	b.idx = append(b.idx, base, base+1, base+2)
}

func (b *wrksMeshBuilder) AddQuad(a, c, d, e [3]float64, uvScale float64) {
	ab := wrksVecSub(c, a)
	ad := wrksVecSub(e, a)
	cr := wrksVecCross(ab, ad)
	if wrksVecLen(cr) < 1e-12 {
		cr = wrksVecCross(wrksVecSub(d, c), wrksVecSub(e, c))
		if wrksVecLen(cr) < 1e-12 {
			return
		}
	}
	n := wrksVecNorm(cr)
	base := uint32(len(b.pos))
	nv := wrksToVec3(n)
	b.pos = append(b.pos, wrksToVec3(a), wrksToVec3(c), wrksToVec3(d), wrksToVec3(e))
	b.nrm = append(b.nrm, nv, nv, nv, nv)
	b.uv = append(b.uv,
		wrksPlanarUV(a, n, uvScale),
		wrksPlanarUV(c, n, uvScale),
		wrksPlanarUV(d, n, uvScale),
		wrksPlanarUV(e, n, uvScale),
	)
	b.idx = append(b.idx, base, base+1, base+2, base, base+2, base+3)
}

func (b *wrksMeshBuilder) AddBox(x0, y0, z0, x1, y1, z1 float64) {
	if x1 < x0 {
		x0, x1 = x1, x0
	}
	if y1 < y0 {
		y0, y1 = y1, y0
	}
	if z1 < z0 {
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

	b.AddQuad(p001, p101, p111, p011, 1.0)
	b.AddQuad(p100, p000, p010, p110, 1.0)
	b.AddQuad(p101, p100, p110, p111, 1.0)
	b.AddQuad(p000, p001, p011, p010, 1.0)
	b.AddQuad(p011, p111, p110, p010, 1.0)
	b.AddQuad(p000, p100, p101, p001, 1.0)
}

func (b *wrksMeshBuilder) AddOrientedBox(center, size [3]float64, rx, ry, rz float64) {
	hx, hy, hz := size[0]*0.5, size[1]*0.5, size[2]*0.5
	if hx < 1e-6 || hy < 1e-6 || hz < 1e-6 {
		return
	}
	pt := func(lx, ly, lz float64) [3]float64 {
		return wrksVecAdd(center, wrksRotEuler([3]float64{lx, ly, lz}, rx, ry, rz))
	}
	p000 := pt(-hx, -hy, -hz)
	p100 := pt(hx, -hy, -hz)
	p110 := pt(hx, hy, -hz)
	p010 := pt(-hx, hy, -hz)
	p001 := pt(-hx, -hy, hz)
	p101 := pt(hx, -hy, hz)
	p111 := pt(hx, hy, hz)
	p011 := pt(-hx, hy, hz)

	b.AddQuad(p001, p101, p111, p011, 1.0)
	b.AddQuad(p100, p000, p010, p110, 1.0)
	b.AddQuad(p101, p100, p110, p111, 1.0)
	b.AddQuad(p000, p001, p011, p010, 1.0)
	b.AddQuad(p011, p111, p110, p010, 1.0)
	b.AddQuad(p000, p100, p101, p001, 1.0)
}

func (b *wrksMeshBuilder) AddBeamBetween(a, c [3]float64, w, h float64) {
	dir := wrksVecSub(c, a)
	length := wrksVecLen(dir)
	if length < 1e-6 {
		return
	}
	fwd := wrksVecScale(dir, 1.0/length)
	up := [3]float64{0, 1, 0}
	if math.Abs(wrksVecDot(fwd, up)) > 0.96 {
		up = [3]float64{1, 0, 0}
	}
	right := wrksVecNorm(wrksVecCross(fwd, up))
	orthoUp := wrksVecNorm(wrksVecCross(right, fwd))

	hw, hh := w*0.5, h*0.5
	pt := func(base [3]float64, sx, sy float64) [3]float64 {
		return wrksVecAdd(base, wrksVecAdd(wrksVecScale(right, sx), wrksVecScale(orthoUp, sy)))
	}
	a0 := pt(a, -hw, -hh)
	a1 := pt(a, hw, -hh)
	a2 := pt(a, hw, hh)
	a3 := pt(a, -hw, hh)
	b0 := pt(c, -hw, -hh)
	b1 := pt(c, hw, -hh)
	b2 := pt(c, hw, hh)
	b3 := pt(c, -hw, hh)

	b.AddQuad(a0, a1, b1, b0, 1.0)
	b.AddQuad(a1, a2, b2, b1, 1.0)
	b.AddQuad(a2, a3, b3, b2, 1.0)
	b.AddQuad(a3, a0, b0, b3, 1.0)
	b.AddQuad(a3, a2, a1, a0, 1.0)
	b.AddQuad(b0, b1, b2, b3, 1.0)
}

// addCylinderBetween builds a tapered or straight cylinder from a to c with optional end caps.
func (b *wrksMeshBuilder) AddCylinderBetween(a, c [3]float64, rA, rB float64, segs int, capA, capB bool) {
	if segs < 5 || (rA <= 0 && rB <= 0) {
		return
	}
	dir := wrksVecSub(c, a)
	length := wrksVecLen(dir)
	if length < 1e-6 {
		return
	}
	axis := wrksVecScale(dir, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(wrksVecDot(axis, ref)) > 0.96 {
		ref = [3]float64{1, 0, 0}
	}
	uAxis := wrksVecNorm(wrksVecCross(ref, axis))
	vAxis := wrksVecNorm(wrksVecCross(axis, uAxis))

	ringPt := func(center [3]float64, r, theta float64) [3]float64 {
		ct, st := math.Cos(theta), math.Sin(theta)
		return wrksVecAdd(center, wrksVecAdd(wrksVecScale(uAxis, r*ct), wrksVecScale(vAxis, r*st)))
	}
	slope := (rA - rB) / length
	ringNrm := func(theta float64) [3]float64 {
		ct, st := math.Cos(theta), math.Sin(theta)
		radial := wrksVecAdd(wrksVecScale(uAxis, ct), wrksVecScale(vAxis, st))
		return wrksVecNorm(wrksVecAdd(radial, wrksVecScale(axis, slope)))
	}

	for i := range segs {
		t0 := 2.0 * math.Pi * float64(i) / float64(segs)
		t1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		u0 := float32(float64(i) / float64(segs))
		u1 := float32(float64(i+1) / float64(segs))

		pA0 := ringPt(a, rA, t0)
		pA1 := ringPt(a, rA, t1)
		pB0 := ringPt(c, rB, t0)
		pB1 := ringPt(c, rB, t1)

		n0 := ringNrm(t0)
		n1 := ringNrm(t1)

		base := uint32(len(b.pos))
		b.pos = append(b.pos, wrksToVec3(pA0), wrksToVec3(pA1), wrksToVec3(pB1), wrksToVec3(pB0))
		b.nrm = append(b.nrm, wrksToVec3(n0), wrksToVec3(n1), wrksToVec3(n1), wrksToVec3(n0))
		b.uv = append(b.uv,
			math3d.Vec2{X: u0, Y: 0},
			math3d.Vec2{X: u1, Y: 0},
			math3d.Vec2{X: u1, Y: float32(length)},
			math3d.Vec2{X: u0, Y: float32(length)},
		)
		b.idx = append(b.idx, base, base+1, base+2, base, base+2, base+3)

		if capA && rA > 1e-6 {
			b.AddTri(a, pA1, pA0, 1.0)
		}
		if capB && rB > 1e-6 {
			b.AddTri(c, pB0, pB1, 1.0)
		}
	}
}

// addHollowPipeBetween builds a thick-walled hollow cylindrical pipe from a to c.
func (b *wrksMeshBuilder) addHollowPipeBetween(a, c [3]float64, rOuter, rInner float64, segs int) {
	if segs < 6 || rOuter <= rInner || rInner <= 0 {
		return
	}
	dir := wrksVecSub(c, a)
	length := wrksVecLen(dir)
	if length < 1e-6 {
		return
	}
	axis := wrksVecScale(dir, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(wrksVecDot(axis, ref)) > 0.96 {
		ref = [3]float64{1, 0, 0}
	}
	uAxis := wrksVecNorm(wrksVecCross(ref, axis))
	vAxis := wrksVecNorm(wrksVecCross(axis, uAxis))

	pt := func(center [3]float64, r, theta float64) [3]float64 {
		ct, st := math.Cos(theta), math.Sin(theta)
		return wrksVecAdd(center, wrksVecAdd(wrksVecScale(uAxis, r*ct), wrksVecScale(vAxis, r*st)))
	}
	radDir := func(theta float64) [3]float64 {
		ct, st := math.Cos(theta), math.Sin(theta)
		return wrksVecAdd(wrksVecScale(uAxis, ct), wrksVecScale(vAxis, st))
	}

	for i := range segs {
		t0 := 2.0 * math.Pi * float64(i) / float64(segs)
		t1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		u0 := float32(float64(i) / float64(segs))
		u1 := float32(float64(i+1) / float64(segs))

		oa0, oa1 := pt(a, rOuter, t0), pt(a, rOuter, t1)
		ob0, ob1 := pt(c, rOuter, t0), pt(c, rOuter, t1)
		ia0, ia1 := pt(a, rInner, t0), pt(a, rInner, t1)
		ib0, ib1 := pt(c, rInner, t0), pt(c, rInner, t1)

		n0 := radDir(t0)
		n1 := radDir(t1)
		in0 := wrksVecScale(n0, -1)
		in1 := wrksVecScale(n1, -1)

		// Outer wall
		base := uint32(len(b.pos))
		b.pos = append(b.pos, wrksToVec3(oa0), wrksToVec3(oa1), wrksToVec3(ob1), wrksToVec3(ob0))
		b.nrm = append(b.nrm, wrksToVec3(n0), wrksToVec3(n1), wrksToVec3(n1), wrksToVec3(n0))
		b.uv = append(b.uv,
			math3d.Vec2{X: u0, Y: 0},
			math3d.Vec2{X: u1, Y: 0},
			math3d.Vec2{X: u1, Y: float32(length)},
			math3d.Vec2{X: u0, Y: float32(length)},
		)
		b.idx = append(b.idx, base, base+1, base+2, base, base+2, base+3)

		// Inner wall (inward-facing normals)
		base = uint32(len(b.pos))
		b.pos = append(b.pos, wrksToVec3(ia1), wrksToVec3(ia0), wrksToVec3(ib0), wrksToVec3(ib1))
		b.nrm = append(b.nrm, wrksToVec3(in1), wrksToVec3(in0), wrksToVec3(in0), wrksToVec3(in1))
		b.uv = append(b.uv,
			math3d.Vec2{X: u1, Y: 0},
			math3d.Vec2{X: u0, Y: 0},
			math3d.Vec2{X: u0, Y: float32(length)},
			math3d.Vec2{X: u1, Y: float32(length)},
		)
		b.idx = append(b.idx, base, base+1, base+2, base, base+2, base+3)

		// End rings
		b.AddQuad(oa1, oa0, ia0, ia1, 1.0)
		b.AddQuad(ob0, ob1, ib1, ib0, 1.0)
	}
}

func (b *wrksMeshBuilder) AddTorus(center [3]float64, majorR, minorR float64, majorSegs, minorSegs int, rx, ry, rz float64) {
	if majorSegs < 6 || minorSegs < 4 || majorR <= 0 || minorR <= 0 {
		return
	}
	ptAndNrm := func(u, v float64) ([3]float64, [3]float64) {
		cu, su := math.Cos(u), math.Sin(u)
		cv, sv := math.Cos(v), math.Sin(v)
		r := majorR + minorR*cv
		lp := [3]float64{r * cu, minorR * sv, r * su}
		ln := [3]float64{cv * cu, sv, cv * su}
		p := wrksVecAdd(center, wrksRotEuler(lp, rx, ry, rz))
		n := wrksVecNorm(wrksRotEuler(ln, rx, ry, rz))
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

			base := uint32(len(b.pos))
			b.pos = append(b.pos, wrksToVec3(p00), wrksToVec3(p01), wrksToVec3(p11), wrksToVec3(p10))
			b.nrm = append(b.nrm, wrksToVec3(n00), wrksToVec3(n01), wrksToVec3(n11), wrksToVec3(n10))
			b.uv = append(b.uv,
				math3d.Vec2{X: tu0, Y: tv0},
				math3d.Vec2{X: tu0, Y: tv1},
				math3d.Vec2{X: tu1, Y: tv1},
				math3d.Vec2{X: tu1, Y: tv0},
			)
			b.idx = append(b.idx, base, base+1, base+2, base, base+2, base+3)
		}
	}
}

func (b *wrksMeshBuilder) ScaleShift(sx, sy, sz, dy float64) {
	for i := range b.pos {
		b.pos[i].X = float32(float64(b.pos[i].X) * sx)
		b.pos[i].Y = float32(float64(b.pos[i].Y)*sy + dy)
		b.pos[i].Z = float32(float64(b.pos[i].Z) * sz)
	}
	if sx != 1 || sy != 1 || sz != 1 {
		invX, invY, invZ := 1.0/sx, 1.0/sy, 1.0/sz
		for i := range b.nrm {
			n := wrksVecNorm([3]float64{
				float64(b.nrm[i].X) * invX,
				float64(b.nrm[i].Y) * invY,
				float64(b.nrm[i].Z) * invZ,
			})
			b.nrm[i] = wrksToVec3(n)
		}
	}
}

func (b *wrksMeshBuilder) InternalAppendFrom(src *wrksMeshBuilder, offset [3]float64, rx, ry, rz, scale float64) {
	if len(src.pos) == 0 || len(src.idx) == 0 {
		return
	}
	base := uint32(len(b.pos))
	for i := range src.pos {
		p := [3]float64{
			float64(src.pos[i].X) * scale,
			float64(src.pos[i].Y) * scale,
			float64(src.pos[i].Z) * scale,
		}
		pr := wrksVecAdd(offset, wrksRotEuler(p, rx, ry, rz))
		n := [3]float64{
			float64(src.nrm[i].X),
			float64(src.nrm[i].Y),
			float64(src.nrm[i].Z),
		}
		nr := wrksVecNorm(wrksRotEuler(n, rx, ry, rz))
		b.pos = append(b.pos, wrksToVec3(pr))
		b.nrm = append(b.nrm, wrksToVec3(nr))
		b.uv = append(b.uv, src.uv[i])
	}
	for _, idx := range src.idx {
		b.idx = append(b.idx, base+idx)
	}
}

func wrksAppendSet(dst, src *wrksBuilderSet, offset [3]float64, rx, ry, rz, scale float64) {
	dstAll := dst.AllBuilders()
	srcAll := src.AllBuilders()
	for i := range dstAll {
		dstAll[i].InternalAppendFrom(srcAll[i], offset, rx, ry, rz, scale)
	}
}

func wrksSetBoundsY(bs *wrksBuilderSet) (float64, float64) {
	minY := math.Inf(1)
	maxY := math.Inf(-1)
	for _, b := range bs.AllBuilders() {
		for _, p := range b.pos {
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

// wrksComputeTangents computes orthogonalized per-vertex Vec4 tangents from positions, normals, UVs, and triangle indices.
func wrksComputeTangents(mesh *render3d.Mesh) {
	if n := len(mesh.Positions); n > 0 && len(mesh.Normals) == n && len(mesh.UVs) == n && authorcore.GenerateGLTFAwareTangents(mesh) == nil {
		return
	}
	n := len(mesh.Positions)
	tan1 := make([][3]float64, n)
	tan2 := make([][3]float64, n)

	for i := 0; i+2 < len(mesh.Indices); i += 3 {
		i0, i1, i2 := mesh.Indices[i], mesh.Indices[i+1], mesh.Indices[i+2]
		if int(i0) >= n || int(i1) >= n || int(i2) >= n {
			continue
		}
		p0, p1, p2 := mesh.Positions[i0], mesh.Positions[i1], mesh.Positions[i2]
		u0, u1, u2 := mesh.UVs[i0], mesh.UVs[i1], mesh.UVs[i2]

		x1, y1, z1 := float64(p1.X-p0.X), float64(p1.Y-p0.Y), float64(p1.Z-p0.Z)
		x2, y2, z2 := float64(p2.X-p0.X), float64(p2.Y-p0.Y), float64(p2.Z-p0.Z)
		s1, t1 := float64(u1.X-u0.X), float64(u1.Y-u0.Y)
		s2, t2 := float64(u2.X-u0.X), float64(u2.Y-u0.Y)

		det := s1*t2 - s2*t1
		if math.Abs(det) < 1e-12 {
			continue
		}
		r := 1.0 / det
		sdir := [3]float64{(t2*x1 - t1*x2) * r, (t2*y1 - t1*y2) * r, (t2*z1 - t1*z2) * r}
		tdir := [3]float64{(s1*x2 - s2*x1) * r, (s1*y2 - s2*y1) * r, (s1*z2 - s2*z1) * r}

		for _, vi := range [3]uint32{i0, i1, i2} {
			tan1[vi] = wrksVecAdd(tan1[vi], sdir)
			tan2[vi] = wrksVecAdd(tan2[vi], tdir)
		}
	}

	tangents := make([]math3d.Vec4, n)
	for i := range n {
		nv := [3]float64{float64(mesh.Normals[i].X), float64(mesh.Normals[i].Y), float64(mesh.Normals[i].Z)}
		t := tan1[i]
		// Gram-Schmidt orthogonalize
		proj := wrksVecSub(t, wrksVecScale(nv, wrksVecDot(nv, t)))
		if wrksVecLen(proj) < 1e-8 {
			ref := [3]float64{1, 0, 0}
			if math.Abs(wrksVecDot(nv, ref)) > 0.9 {
				ref = [3]float64{0, 0, 1}
			}
			proj = wrksVecCross(nv, ref)
		}
		proj = wrksVecNorm(proj)
		w := float32(1.0)
		if wrksVecDot(wrksVecCross(nv, t), tan2[i]) < 0 {
			w = -1.0
		}
		tangents[i] = math3d.Vec4{X: float32(proj[0]), Y: float32(proj[1]), Z: float32(proj[2]), W: w}
	}
	mesh.Tangents = tangents
}

// BuildWorksiteKit generates a deterministic procedural construction site, scaffolding,
// or heavy-machinery prop aligned flush to y = 0 with clean UVs, outward unit normals,
// tangents, and realistic multi-material PBR slots.
func BuildWorksiteKit(opts WorksiteOptions) (*scenemodel.Built, WorksiteReport, error) {
	norm, err := wrksResolveOptions(opts)
	if err != nil {
		return nil, WorksiteReport{}, err
	}

	rng := wrksNewRNG(norm.seed)
	var bs wrksBuilderSet

	switch norm.kind {
	case WorksiteCraneBase:
		wrksBuildCraneBase(&bs, norm.defDims.width, norm.defDims.depth, norm.defDims.height, rng)
	case WorksiteCementMixer:
		wrksBuildCementMixer(&bs, norm.defDims.width, norm.defDims.depth, norm.defDims.height, rng)
	case WorksiteRebarPallet:
		wrksBuildRebarPallet(&bs, norm.defDims.width, norm.defDims.depth, norm.defDims.height, rng)
	case WorksiteTrafficCones:
		wrksBuildTrafficCones(&bs, norm.defDims.width, norm.defDims.depth, norm.defDims.height, rng)
	case WorksitePortaCabin:
		wrksBuildPortaCabin(&bs, norm.defDims.width, norm.defDims.depth, norm.defDims.height, rng)
	case WorksitePipeTrench:
		wrksBuildPipeTrench(&bs, norm.defDims.width, norm.defDims.depth, norm.defDims.height, rng)
	case WorksiteScaffoldFrame:
		wrksBuildScaffoldFrame(&bs, norm.defDims.width, norm.defDims.depth, norm.defDims.height, rng)
	case WorksiteYard:
		wrksBuildWorksiteYard(&bs, norm.defDims.width, norm.defDims.depth, norm.defDims.height, rng)
	}

	sx := norm.width / norm.defDims.width
	sy := norm.height / norm.defDims.height
	sz := norm.depth / norm.defDims.depth

	minY, _ := wrksSetBoundsY(&bs)
	dy := 0.0
	if !math.IsInf(minY, 0) {
		dy = -minY * sy
	}
	for _, b := range bs.AllBuilders() {
		b.ScaleShift(sx, sy, sz, dy)
	}

	type wrksSlot struct {
		name         string
		builder      *wrksMeshBuilder
		color        math3d.Vec4
		roughness    float32
		metallic     float32
		emissive     math3d.Vec3
		transmission float32
		ior          float32
		alphaMode    render3d.AlphaMode
		doubleSided  bool
	}

	slots := []wrksSlot{
		{
			name:      "industrial_yellow_paint",
			builder:   &bs.yellowPaint,
			color:     math3d.Vec4{X: 0.92, Y: 0.70, Z: 0.08, W: 1.0},
			roughness: 0.36,
			metallic:  0.15,
		},
		{
			name:      "galvanized_steel",
			builder:   &bs.galvSteel,
			color:     math3d.Vec4{X: 0.66, Y: 0.69, Z: 0.72, W: 1.0},
			roughness: 0.34,
			metallic:  0.86,
		},
		{
			name:      "weathered_plywood",
			builder:   &bs.plywood,
			color:     math3d.Vec4{X: 0.58, Y: 0.45, Z: 0.30, W: 1.0},
			roughness: 0.82,
			metallic:  0.00,
		},
		{
			name:      "poured_concrete",
			builder:   &bs.concrete,
			color:     math3d.Vec4{X: 0.55, Y: 0.54, Z: 0.51, W: 1.0},
			roughness: 0.88,
			metallic:  0.00,
		},
		{
			name:      "safety_orange_plastic",
			builder:   &bs.safetyOrg,
			color:     math3d.Vec4{X: 0.95, Y: 0.32, Z: 0.05, W: 1.0},
			roughness: 0.38,
			metallic:  0.02,
		},
		{
			name:      "rusty_rebar",
			builder:   &bs.rustyRebar,
			color:     math3d.Vec4{X: 0.42, Y: 0.22, Z: 0.14, W: 1.0},
			roughness: 0.76,
			metallic:  0.62,
		},
		{
			name:      "reflective_white_tape",
			builder:   &bs.reflectTape,
			color:     math3d.Vec4{X: 0.94, Y: 0.95, Z: 0.96, W: 1.0},
			roughness: 0.18,
			metallic:  0.12,
			emissive:  math3d.Vec3{X: 0.18, Y: 0.19, Z: 0.20},
		},
		{
			name:      "corrugated_metal",
			builder:   &bs.corrugated,
			color:     math3d.Vec4{X: 0.36, Y: 0.43, Z: 0.48, W: 1.0},
			roughness: 0.42,
			metallic:  0.78,
		},
		{
			name:      "heavy_rubber",
			builder:   &bs.rubber,
			color:     math3d.Vec4{X: 0.12, Y: 0.13, Z: 0.14, W: 1.0},
			roughness: 0.86,
			metallic:  0.02,
		},
		{
			name:         "cabin_glass",
			builder:      &bs.glass,
			color:        math3d.Vec4{X: 0.28, Y: 0.44, Z: 0.54, W: 0.45},
			roughness:    0.08,
			metallic:     0.10,
			transmission: 0.50,
			ior:          1.50,
			alphaMode:    render3d.AlphaBlend,
			doubleSided:  true,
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
		if len(sl.builder.pos) == 0 || len(sl.builder.idx) == 0 {
			continue
		}
		mesh := sceneuvupright.Mesh(render3d.Mesh{
			Positions: sl.builder.pos,
			Normals:   sl.builder.nrm,
			UVs:       sl.builder.uv,
			Indices:   authorwinding.FaceOutward(sl.builder.pos, sl.builder.nrm, sl.builder.idx),
		})
		if len(mesh.UVs) != len(mesh.Positions) {
			hasUVs = false
		}
		wrksComputeTangents(&mesh)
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
		return nil, WorksiteReport{}, fmt.Errorf("author: worksite kind %q produced no geometry", norm.kind)
	}

	nodeName := "worksite_" + strings.ReplaceAll(string(norm.kind), "-", "_")
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, WorksiteReport{}, err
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

	report := WorksiteReport{
		Kind:        norm.kind,
		Width:       norm.width,
		Depth:       norm.depth,
		Height:      norm.height,
		Seed:        norm.seed,
		Meshes:      len(parts),
		Materials:   usedMats,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Bounds:      bounds,
		HasUVs:      hasUVs,
		HasTangents: hasTangents,
	}
	return built, report, nil
}

// WriteWorksiteGLB builds a procedural worksite prop and writes it as a binary glTF (.glb) file.
func WriteWorksiteGLB(outPath string, opts WorksiteOptions) (WorksiteReport, int, error) {
	built, report, err := BuildWorksiteKit(opts)
	if err != nil {
		return WorksiteReport{}, 0, err
	}
	glbBytes, glbRep, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return WorksiteReport{}, 0, fmt.Errorf("author: export worksite GLB: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return WorksiteReport{}, 0, err
	}
	if err := mediaexr.WriteFile(outPath, glbBytes); err != nil {
		return WorksiteReport{}, 0, err
	}
	report.Meshes = glbRep.Meshes
	return report, len(glbBytes), nil
}

// -----------------------------------------------------------------------------
// 1. crane-base: Tower crane concrete ballast pad, steel anchor shoes & lattice mast
// -----------------------------------------------------------------------------

func wrksBuildCraneBase(bs *wrksBuilderSet, w, d, h float64, rng *wrksRNG) {
	hw, hd := w*0.5, d*0.5
	padH := 0.42
	// Poured concrete base foundation slab.
	bs.concrete.AddBox(-hw, 0, -hd, hw, padH, hd)

	// Cruciform steel outrigger base beams.
	armW := 0.46
	armH := 0.34
	bs.yellowPaint.AddBox(-hw*0.92, padH, -armW*0.5, hw*0.92, padH+armH, armW*0.5)
	bs.yellowPaint.AddBox(-armW*0.5, padH, -hd*0.92, armW*0.5, padH+armH, hd*0.92)

	// Corner leveling footpads and heavy anchor bolts.
	footPos := [4][2]float64{
		{-hw * 0.86, 0}, {hw * 0.86, 0},
		{0, -hd * 0.86}, {0, hd * 0.86},
	}
	for _, fp := range footPos {
		bs.galvSteel.AddBox(fp[0]-0.32, padH-0.02, fp[1]-0.32, fp[0]+0.32, padH+0.08, fp[1]+0.32)
		for _, bx := range []float64{-0.22, 0.22} {
			for _, bz := range []float64{-0.22, 0.22} {
				bs.galvSteel.AddCylinderBetween(
					[3]float64{fp[0] + bx, padH + 0.08, fp[1] + bz},
					[3]float64{fp[0] + bx, padH + 0.22, fp[1] + bz},
					0.032, 0.032, 8, false, true,
				)
			}
		}
	}

	// Stacked precast concrete ballast blocks in the 4 quadrants around the mast.
	blockW := hw * 0.56
	blockD := hd * 0.56
	blockH := 0.38
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			cx := sx * hw * 0.54
			cz := sz * hd * 0.54
			for tier := range 2 {
				y0 := padH + float64(tier)*(blockH+0.03)
				jitter := rng.RangeF(-0.02, 0.02)
				bs.concrete.AddOrientedBox(
					[3]float64{cx + jitter, y0 + blockH*0.5, cz - jitter},
					[3]float64{blockW, blockH, blockD},
					0, rng.RangeF(-0.03, 0.03), 0,
				)
				// Galvanized lifting eyes on top tier.
				if tier == 1 {
					bs.galvSteel.AddTorus([3]float64{cx - blockW*0.25, y0 + blockH + 0.04, cz}, 0.06, 0.016, 10, 6, math.Pi*0.5, 0, 0)
					bs.galvSteel.AddTorus([3]float64{cx + blockW*0.25, y0 + blockH + 0.04, cz}, 0.06, 0.016, 10, 6, math.Pi*0.5, 0, 0)
				}
			}
		}
	}

	// Open-lattice tower crane mast (4 corner chords + horizontal frames + diagonal X-bracing).
	mastHalf := min(w, d) * 0.19
	mastBaseY := padH + armH
	mastTopY := h - 0.65
	chordR := 0.085
	corners := [4][2]float64{
		{-mastHalf, -mastHalf},
		{mastHalf, -mastHalf},
		{mastHalf, mastHalf},
		{-mastHalf, mastHalf},
	}

	// Corner mast shoes and diagonal gusset struts to cruciform base.
	for _, c := range corners {
		bs.yellowPaint.AddBox(c[0]-0.11, mastBaseY, c[1]-0.11, c[0]+0.11, mastTopY, c[1]+0.11)
		// Gusset brace from outrigger to lower mast.
		bs.yellowPaint.AddBeamBetween(
			[3]float64{c[0] * 1.9, padH + armH*0.85, c[1] * 1.9},
			[3]float64{c[0], mastBaseY + 1.15, c[1]},
			0.12, 0.12,
		)
		// High-strength splice pins every 2 metres.
		for py := mastBaseY + 1.4; py < mastTopY-0.3; py += 1.6 {
			bs.galvSteel.AddBox(c[0]-0.135, py-0.05, c[1]-0.135, c[0]+0.135, py+0.05, c[1]+0.135)
		}
	}

	// Lattice bays along height.
	bays := 5
	bayH := (mastTopY - mastBaseY) / float64(bays)
	for bi := range bays {
		y0 := mastBaseY + float64(bi)*bayH
		y1 := y0 + bayH
		for side := range 4 {
			c0 := corners[side]
			c1 := corners[(side+1)%4]
			// Horizontal girt at top of bay.
			bs.yellowPaint.AddBeamBetween(
				[3]float64{c0[0], y1, c0[1]},
				[3]float64{c1[0], y1, c1[1]},
				0.075, 0.075,
			)
			// Alternating K/X diagonal bracing.
			bs.yellowPaint.AddBeamBetween(
				[3]float64{c0[0], y0, c0[1]},
				[3]float64{c1[0], y1, c1[1]},
				0.065, 0.065,
			)
			bs.yellowPaint.AddBeamBetween(
				[3]float64{c1[0], y0, c1[1]},
				[3]float64{c0[0], y1, c0[1]},
				0.055, 0.055,
			)
		}
		// Internal galvanized rest grate every second bay.
		if bi == 2 {
			bs.galvSteel.AddBox(-mastHalf*0.85, y1-0.04, -mastHalf*0.85, mastHalf*0.85, y1, mastHalf*0.85)
		}
	}

	// Internal climbing ladder with safety cage hoops.
	ladZ := mastHalf * 0.58
	bs.galvSteel.AddCylinderBetween([3]float64{-0.20, mastBaseY, ladZ}, [3]float64{-0.20, mastTopY, ladZ}, 0.022, 0.022, 8, true, true)
	bs.galvSteel.AddCylinderBetween([3]float64{0.20, mastBaseY, ladZ}, [3]float64{0.20, mastTopY, ladZ}, 0.022, 0.022, 8, true, true)
	for ry := mastBaseY + 0.28; ry < mastTopY-0.15; ry += 0.30 {
		bs.galvSteel.AddCylinderBetween([3]float64{-0.20, ry, ladZ}, [3]float64{0.20, ry, ladZ}, 0.014, 0.014, 8, false, false)
	}
	for hy := mastBaseY + 1.8; hy < mastTopY-0.4; hy += 1.15 {
		bs.galvSteel.AddTorus([3]float64{0, hy, ladZ - 0.24}, 0.34, 0.015, 14, 6, 0, 0, 0)
	}

	// Upper slewing ring collar & maintenance platform.
	bs.galvSteel.AddCylinderBetween([3]float64{0, mastTopY, 0}, [3]float64{0, mastTopY + 0.38, 0}, mastHalf*1.12, mastHalf*1.08, 20, true, true)
	bs.yellowPaint.AddCylinderBetween([3]float64{0, mastTopY + 0.38, 0}, [3]float64{0, h, 0}, mastHalf*0.92, mastHalf*0.92, 16, true, true)

	// Maintenance walkway collar with safety orange/white hazard stripes.
	platW := mastHalf * 1.48
	bs.galvSteel.AddBox(-platW, mastTopY-0.06, -platW, platW, mastTopY, platW)
	bs.safetyOrg.AddBox(-platW, mastTopY, platW-0.05, platW, mastTopY+0.14, platW+0.01)
	bs.reflectTape.AddBox(-platW*0.7, mastTopY+0.03, platW+0.01, platW*0.7, mastTopY+0.11, platW+0.02)

	// Hazard warning stripes on lower outrigger tips.
	_ = chordR
	bs.safetyOrg.AddBox(-hw*0.93, padH+0.04, -armW*0.51, -hw*0.62, padH+armH-0.04, armW*0.51)
	bs.reflectTape.AddBox(-hw*0.84, padH+0.09, -armW*0.52, -hw*0.71, padH+armH-0.09, armW*0.52)
	bs.safetyOrg.AddBox(hw*0.62, padH+0.04, -armW*0.51, hw*0.93, padH+armH-0.04, armW*0.51)
	bs.reflectTape.AddBox(hw*0.71, padH+0.09, -armW*0.52, hw*0.84, padH+armH-0.09, armW*0.52)
}

// -----------------------------------------------------------------------------
// 2. cement-mixer: Towable rotating-drum concrete mixer with wheels & motor housing
// -----------------------------------------------------------------------------

func wrksBuildCementMixer(bs *wrksBuilderSet, w, d, h float64, rng *wrksRNG) {
	wheelR := 0.28
	wheelW := 0.14
	axleY := wheelR
	axleZ := -d * 0.10
	trackHalf := w*0.5 - wheelW*0.6

	// Dual rubber tires with galvanized steel wheel hubs.
	for _, sx := range []float64{-1, 1} {
		wx := sx * trackHalf
		bs.rubber.AddTorus([3]float64{wx, axleY, axleZ}, wheelR*0.72, wheelR*0.28, 18, 10, 0, 0, math.Pi*0.5)
		bs.galvSteel.AddCylinderBetween(
			[3]float64{wx - wheelW*0.42, axleY, axleZ},
			[3]float64{wx + wheelW*0.42, axleY, axleZ},
			wheelR*0.48, wheelR*0.48, 14, true, true,
		)
	}
	// Steel axle beam.
	bs.galvSteel.AddCylinderBetween(
		[3]float64{-trackHalf, axleY, axleZ},
		[3]float64{trackHalf, axleY, axleZ},
		0.036, 0.036, 10, true, true,
	)

	// Yellow tubular A-frame tow chassis & front hitch leg.
	frameY := axleY + 0.14
	bs.yellowPaint.AddBeamBetween([3]float64{-trackHalf * 0.85, frameY, axleZ - 0.55}, [3]float64{0, frameY, d * 0.46}, 0.07, 0.07)
	bs.yellowPaint.AddBeamBetween([3]float64{trackHalf * 0.85, frameY, axleZ - 0.55}, [3]float64{0, frameY, d * 0.46}, 0.07, 0.07)
	bs.yellowPaint.AddBox(-trackHalf*0.88, frameY-0.04, axleZ-0.58, trackHalf*0.88, frameY+0.04, axleZ-0.50)
	bs.yellowPaint.AddBox(-trackHalf*0.72, frameY-0.04, axleZ+0.06, trackHalf*0.72, frameY+0.04, axleZ+0.14)

	// Front support leg & tow ball coupler.
	bs.galvSteel.AddBox(-0.04, 0, d*0.30, 0.04, frameY, d*0.38)
	bs.galvSteel.AddBox(-0.14, 0, d*0.26, 0.14, 0.04, d*0.42)
	bs.galvSteel.AddCylinderBetween([3]float64{0, frameY, d * 0.44}, [3]float64{0, frameY, d * 0.52}, 0.035, 0.045, 10, true, true)

	// Rear engine & gearbox housing with louver vents & exhaust stack.
	engZ0 := axleZ - 0.62
	engZ1 := axleZ - 0.12
	bs.yellowPaint.AddBox(-0.36, frameY+0.04, engZ0, 0.36, frameY+0.62, engZ1)
	bs.galvSteel.AddBox(-0.37, frameY+0.16, engZ0+0.08, -0.35, frameY+0.52, engZ1-0.08)
	bs.galvSteel.AddBox(0.35, frameY+0.16, engZ0+0.08, 0.37, frameY+0.52, engZ1-0.08)
	bs.rustyRebar.AddCylinderBetween([3]float64{0.24, frameY + 0.62, engZ0 + 0.14}, [3]float64{0.24, frameY + 0.96, engZ0 + 0.14}, 0.026, 0.022, 10, true, true)

	// Drum yoke uprights & tilt pivot.
	pivotY := frameY + 0.66
	pivotZ := axleZ + 0.14
	bs.yellowPaint.AddBeamBetween([3]float64{-0.48, frameY, axleZ - 0.05}, [3]float64{-0.48, pivotY, pivotZ}, 0.065, 0.065)
	bs.yellowPaint.AddBeamBetween([3]float64{0.48, frameY, axleZ - 0.05}, [3]float64{0.48, pivotY, pivotZ}, 0.065, 0.065)
	bs.yellowPaint.AddBeamBetween([3]float64{-0.48, pivotY, pivotZ}, [3]float64{0.48, pivotY, pivotZ}, 0.06, 0.06)

	// Tilted multi-section conical mixing drum with gear ring & internal paddles.
	tilt := 0.56 + rng.RangeF(-0.08, 0.08)
	dirY, dirZ := math.Sin(tilt), math.Cos(tilt)
	drumBase := [3]float64{0, pivotY - 0.18*dirY, pivotZ - 0.18*dirZ}
	drumMid := [3]float64{0, pivotY + 0.24*dirY, pivotZ + 0.24*dirZ}
	drumNeck := [3]float64{0, pivotY + 0.68*dirY, pivotZ + 0.68*dirZ}
	drumMouth := [3]float64{0, pivotY + 0.86*dirY, pivotZ + 0.86*dirZ}

	// Lower bowl (closed bottom) + waist gear ring + upper frustum + open mouth lip.
	bs.yellowPaint.AddCylinderBetween(drumBase, drumMid, 0.26, 0.44, 20, true, false)
	bs.galvSteel.AddCylinderBetween(
		[3]float64{0, drumMid[1] - 0.04*dirY, drumMid[2] - 0.04*dirZ},
		[3]float64{0, drumMid[1] + 0.04*dirY, drumMid[2] + 0.04*dirZ},
		0.465, 0.465, 20, true, true,
	)
	from := len(bs.yellowPaint.idx)
	bs.yellowPaint.AddCylinderBetween(drumMid, drumNeck, 0.44, 0.30, 20, false, false)
	authorwinding.Thicken(&bs.yellowPaint.pos, &bs.yellowPaint.nrm, &bs.yellowPaint.uv, &bs.yellowPaint.idx, from, 0.02)
	bs.galvSteel.addHollowPipeBetween(drumNeck, drumMouth, 0.31, 0.26, 20)

	// Concrete residue patch inside the mouth rim.
	bs.concrete.AddCylinderBetween(drumMid, drumNeck, 0.24, 0.20, 14, true, true)

	// Hand-crank tilt wheel on the left side.
	wheelCenter := [3]float64{-0.62, pivotY, pivotZ}
	bs.galvSteel.AddCylinderBetween([3]float64{-0.48, pivotY, pivotZ}, wheelCenter, 0.028, 0.028, 8, false, true)
	bs.safetyOrg.AddTorus(wheelCenter, 0.24, 0.022, 16, 8, 0, 0, math.Pi*0.5)
	for sp := range 4 {
		a := float64(sp) * math.Pi * 0.5
		bs.galvSteel.AddBeamBetween(
			wheelCenter,
			[3]float64{wheelCenter[0], wheelCenter[1] + 0.23*math.Cos(a), wheelCenter[2] + 0.23*math.Sin(a)},
			0.022, 0.022,
		)
	}

	// Reflective safety strip on rear engine fender.
	bs.safetyOrg.AddBox(-0.34, frameY+0.48, engZ0-0.01, 0.34, frameY+0.58, engZ0)
	bs.reflectTape.AddBox(-0.26, frameY+0.50, engZ0-0.015, 0.26, frameY+0.56, engZ0-0.005)
	_ = h
}

// -----------------------------------------------------------------------------
// 3. rebar-pallet: Timber construction pallet loaded with bundled rusty rebar
// -----------------------------------------------------------------------------

func wrksBuildRebarPallet(bs *wrksBuilderSet, w, d, h float64, rng *wrksRNG) {
	hw, hd := w*0.5, d*0.5
	palletH := 0.16

	// 3 longitudinal timber stringers.
	for _, sz := range []float64{-hd * 0.82, 0, hd * 0.82} {
		bs.plywood.AddBox(-hw*0.95, 0, sz-0.055, hw*0.95, 0.11, sz+0.055)
	}
	// 9 top deck boards with realistic plank gaps.
	planks := 9
	plankSpan := (w * 0.92) / float64(planks)
	for i := range planks {
		x0 := -hw*0.92 + float64(i)*plankSpan + 0.015
		x1 := x0 + plankSpan - 0.03
		bs.plywood.AddBox(x0, 0.11, -hd*0.96, x1, palletH, hd*0.96)
	}

	// 2 stacked bundles of deformed rusty rebar separated by timber dunnage battens.
	bundleLayers := 2
	for layer := range bundleLayers {
		baseY := palletH + float64(layer)*0.34
		// Timber dunnage battens under each bundle.
		for _, bx := range []float64{-hw * 0.62, 0, hw * 0.62} {
			bs.plywood.AddBox(bx-0.05, baseY, -hd*0.86, bx+0.05, baseY+0.055, hd*0.86)
		}
		barStartY := baseY + 0.085
		// 5x3 grid of individual long rebar rods per layer.
		for row := range 3 {
			for col := range 6 {
				zPos := -hd*0.66 + float64(col)*(hd*1.32/5.0) + rng.RangeF(-0.012, 0.012)
				yPos := barStartY + float64(row)*0.068
				lenJitter := rng.RangeF(-0.08, 0.08)
				xA := -hw*0.98 + lenJitter
				xB := hw*0.98 + lenJitter*0.5
				bs.rustyRebar.AddCylinderBetween(
					[3]float64{xA, yPos, zPos},
					[3]float64{xB, yPos, zPos},
					0.022, 0.022, 8, true, true,
				)
				// Safety orange rebar end caps on exposed front rods.
				if row == 2 && col%2 == 0 {
					bs.safetyOrg.AddCylinderBetween(
						[3]float64{xB, yPos, zPos},
						[3]float64{xB + 0.065, yPos, zPos},
						0.030, 0.024, 8, true, true,
					)
				}
			}
		}

		// Galvanized steel strapping bands binding the rebar stack.
		for _, sx := range []float64{-hw * 0.52, hw * 0.52} {
			bs.galvSteel.AddBox(sx-0.022, baseY+0.05, -hd*0.74, sx+0.022, baseY+0.27, -hd*0.71)
			bs.galvSteel.AddBox(sx-0.022, baseY+0.05, hd*0.71, sx+0.022, baseY+0.27, hd*0.74)
			bs.galvSteel.AddBox(sx-0.022, baseY+0.25, -hd*0.74, sx+0.022, baseY+0.28, hd*0.74)
		}
	}

	// Bent U-stirrup rebar stack resting on top.
	topY := palletH + float64(bundleLayers)*0.34 + 0.02
	for i := range 5 {
		sx := -0.42 + float64(i)*0.21
		bs.rustyRebar.AddBeamBetween([3]float64{sx, topY, -0.34}, [3]float64{sx, topY, 0.34}, 0.024, 0.024)
		bs.rustyRebar.AddBeamBetween([3]float64{sx, topY, -0.34}, [3]float64{sx, topY + 0.14, -0.34}, 0.024, 0.024)
		bs.rustyRebar.AddBeamBetween([3]float64{sx, topY, 0.34}, [3]float64{sx, topY + 0.14, 0.34}, 0.024, 0.024)
	}

	// Shipping manifest clipboard/tag wired to the front face.
	bs.reflectTape.AddBox(-0.18, palletH+0.12, hd*0.75, 0.18, palletH+0.34, hd*0.77)
	_ = h
}

// -----------------------------------------------------------------------------
// 4. traffic-cones: Safety cone cluster, weighted rubber bases & A-frame barricade
// -----------------------------------------------------------------------------

func wrksAddTrafficCone(bs *wrksBuilderSet, cx, cz, coneH float64) {
	baseW := coneH * 0.44
	baseH := 0.055
	// Heavy octagonal-chamfered black rubber base.
	bs.rubber.AddBox(cx-baseW*0.5, 0, cz-baseW*0.5, cx+baseW*0.5, baseH, cz+baseW*0.5)
	// Lower safety orange cone skirt.
	rBot := baseW * 0.34
	rTop := 0.042
	y1 := baseH + (coneH-baseH)*0.42
	y2 := baseH + (coneH-baseH)*0.58
	y3 := baseH + (coneH-baseH)*0.72
	y4 := baseH + (coneH-baseH)*0.84
	rAt := func(y float64) float64 {
		t := (y - baseH) / (coneH - baseH)
		return rBot*(1-t) + rTop*t
	}

	bs.safetyOrg.AddCylinderBetween([3]float64{cx, baseH, cz}, [3]float64{cx, y1, cz}, rBot, rAt(y1), 14, true, false)
	// Lower reflective white collar.
	bs.reflectTape.AddCylinderBetween([3]float64{cx, y1, cz}, [3]float64{cx, y2, cz}, rAt(y1)+0.004, rAt(y2)+0.004, 14, false, false)
	// Middle orange band.
	bs.safetyOrg.AddCylinderBetween([3]float64{cx, y2, cz}, [3]float64{cx, y3, cz}, rAt(y2), rAt(y3), 14, false, false)
	// Upper reflective white collar.
	bs.reflectTape.AddCylinderBetween([3]float64{cx, y3, cz}, [3]float64{cx, y4, cz}, rAt(y3)+0.004, rAt(y4)+0.004, 14, false, false)
	// Top orange tip.
	bs.safetyOrg.AddCylinderBetween([3]float64{cx, y4, cz}, [3]float64{cx, coneH, cz}, rAt(y4), rTop, 14, false, true)
}

func wrksBuildTrafficCones(bs *wrksBuilderSet, w, d, h float64, rng *wrksRNG) {
	hw, hd := w*0.5, d*0.5
	coneH := min(h*0.72, 0.78)

	// 4 traffic cones flanking a roadwork A-frame barricade.
	coneCoords := [][2]float64{
		{-hw * 0.82, hd * 0.34},
		{-hw * 0.36, hd * 0.42},
		{hw * 0.38, hd * 0.38},
		{hw * 0.82, hd * 0.28},
	}
	for _, cc := range coneCoords {
		jx := rng.RangeF(-0.05, 0.05)
		jz := rng.RangeF(-0.05, 0.05)
		wrksAddTrafficCone(bs, cc[0]+jx, cc[1]+jz, coneH)
	}

	// Retractable safety bar linking the left pair of cones.
	barY := coneH * 0.88
	bs.yellowPaint.AddCylinderBetween(
		[3]float64{-hw * 0.82, barY, hd * 0.34},
		[3]float64{-hw * 0.36, barY, hd * 0.42},
		0.022, 0.022, 10, true, true,
	)

	// Center A-frame construction barricade with reflective hazard rails.
	barW := w * 0.56
	barH := h
	legSpread := d * 0.34
	for _, sx := range []float64{-barW * 0.44, barW * 0.44} {
		// Galvanized steel A-frame legs.
		bs.galvSteel.AddBeamBetween([3]float64{sx, 0, -legSpread}, [3]float64{sx, barH, -0.04}, 0.045, 0.045)
		bs.galvSteel.AddBeamBetween([3]float64{sx, 0, legSpread * 0.4}, [3]float64{sx, barH, 0.04}, 0.045, 0.045)
		bs.galvSteel.AddBeamBetween([3]float64{sx, barH * 0.36, -legSpread * 0.65}, [3]float64{sx, barH * 0.36, legSpread * 0.26}, 0.032, 0.032)
	}
	// Top & bottom barricade rails with alternating orange & reflective white panels.
	for _, ry := range []float64{barH * 0.52, barH * 0.80} {
		railH := 0.20
		segs := 6
		segW := barW / float64(segs)
		for si := range segs {
			x0 := -barW*0.5 + float64(si)*segW
			x1 := x0 + segW
			if si%2 == 0 {
				bs.safetyOrg.AddBox(x0, ry-railH*0.5, -0.06, x1, ry+railH*0.5, 0.06)
			} else {
				bs.reflectTape.AddBox(x0, ry-railH*0.5, -0.06, x1, ry+railH*0.5, 0.06)
			}
		}
	}
	// Amber warning flasher housing mounted on barricade top rail.
	bs.yellowPaint.AddBox(-0.08, barH-0.02, -0.06, 0.08, barH+0.12, 0.06)
	bs.safetyOrg.AddCylinderBetween([3]float64{0, barH + 0.12, 0}, [3]float64{0, barH + 0.24, 0}, 0.065, 0.065, 12, true, true)
}

// -----------------------------------------------------------------------------
// 5. porta-cabin: Modular corrugated-metal site office with steps, windows & HVAC
// -----------------------------------------------------------------------------

func wrksBuildPortaCabin(bs *wrksBuilderSet, w, d, h float64, rng *wrksRNG) {
	hw, hd := w*0.5, d*0.5
	blockH := 0.22
	floorY := blockH + 0.14
	roofY := h - 0.34

	// 6 precast concrete leveling blocks under the cabin skid frame.
	for _, bx := range []float64{-hw * 0.88, 0, hw * 0.88} {
		for _, bz := range []float64{-hd * 0.84, hd * 0.84} {
			bs.concrete.AddBox(bx-0.22, 0, bz-0.22, bx+0.22, blockH, bz+0.22)
		}
	}

	// Heavy galvanized steel perimeter chassis & ISO corner posts.
	bs.galvSteel.AddBox(-hw, blockH, -hd, hw, floorY, hd)
	bs.galvSteel.AddBox(-hw, roofY, -hd, hw, roofY+0.14, hd)
	for _, cx := range []float64{-hw + 0.08, hw - 0.08} {
		for _, cz := range []float64{-hd + 0.08, hd - 0.08} {
			bs.galvSteel.AddBox(cx-0.09, blockH, cz-0.09, cx+0.09, roofY+0.15, cz+0.09)
		}
	}

	// Main corrugated metal cabin body.
	bs.corrugated.AddBox(-hw+0.08, floorY, -hd+0.08, hw-0.08, roofY, hd-0.08)

	// 3D vertical corrugation ribs along front, back, and side walls.
	ribPitch := 0.24
	for rx := -hw + 0.24; rx <= hw-0.24; rx += ribPitch {
		// Back wall ribs
		bs.corrugated.AddBox(rx-0.035, floorY+0.04, -hd+0.04, rx+0.035, roofY-0.04, -hd+0.09)
		// Front wall ribs (skip door & window openings)
		inDoor := rx > -hw*0.78 && rx < -hw*0.36
		inWin1 := rx > -hw*0.14 && rx < hw*0.26
		inWin2 := rx > hw*0.42 && rx < hw*0.80
		if !inDoor && !inWin1 && !inWin2 {
			bs.corrugated.AddBox(rx-0.035, floorY+0.04, hd-0.09, rx+0.035, roofY-0.04, hd-0.04)
		}
	}
	for rz := -hd + 0.24; rz <= hd-0.24; rz += ribPitch {
		bs.corrugated.AddBox(-hw+0.04, floorY+0.04, rz-0.035, -hw+0.09, roofY-0.04, rz+0.035)
		bs.corrugated.AddBox(hw-0.09, floorY+0.04, rz-0.035, hw-0.04, roofY-0.04, rz+0.035)
	}

	// Recessed steel entry door with drip awning, handle, and galvanized entry steps.
	doorX0, doorX1 := -hw*0.74, -hw*0.40
	doorTop := floorY + 2.04
	bs.galvSteel.AddBox(doorX0-0.06, floorY, hd-0.07, doorX1+0.06, doorTop+0.06, hd+0.03)
	bs.yellowPaint.AddBox(doorX0, floorY+0.02, hd-0.04, doorX1, doorTop, hd+0.02)
	// Door push-bar handle & small vision lite.
	bs.galvSteel.AddBox(doorX0+0.10, floorY+1.02, hd+0.02, doorX1-0.10, floorY+1.08, hd+0.09)
	bs.glass.AddBox(doorX0+0.18, floorY+1.36, hd+0.01, doorX1-0.18, floorY+1.82, hd+0.035)
	// Rain awning over door.
	bs.galvSteel.AddOrientedBox([3]float64{(doorX0 + doorX1) * 0.5, doorTop + 0.12, hd + 0.24}, [3]float64{doorX1 - doorX0 + 0.34, 0.05, 0.54}, 0.14, 0, 0)

	// Entry steps & handrail.
	stepW := (doorX1 - doorX0) + 0.24
	stepCX := (doorX0 + doorX1) * 0.5
	bs.galvSteel.AddBox(stepCX-stepW*0.5, floorY-0.18, hd+0.02, stepCX+stepW*0.5, floorY-0.12, hd+0.44)
	bs.galvSteel.AddBox(stepCX-stepW*0.5, floorY-0.34, hd+0.36, stepCX+stepW*0.5, floorY-0.28, hd+0.72)
	bs.galvSteel.AddBeamBetween([3]float64{stepCX + stepW*0.48, 0, hd + 0.68}, [3]float64{stepCX + stepW*0.48, floorY + 0.72, hd + 0.68}, 0.036, 0.036)
	bs.galvSteel.AddBeamBetween([3]float64{stepCX + stepW*0.48, floorY + 0.72, hd + 0.68}, [3]float64{stepCX + stepW*0.48, floorY + 0.92, hd + 0.04}, 0.036, 0.036)

	// Two glazed windows with galvanized aluminum frames & security grilles.
	winRanges := [2][2]float64{{-hw * 0.12, hw * 0.24}, {hw * 0.44, hw * 0.78}}
	winY0, winY1 := floorY+0.92, floorY+1.86
	for _, wr := range winRanges {
		bs.galvSteel.AddBox(wr[0]-0.05, winY0-0.05, hd-0.06, wr[1]+0.05, winY1+0.05, hd+0.04)
		bs.glass.AddBox(wr[0], winY0, hd-0.02, wr[1], winY1, hd+0.02)
		// Security grille bars.
		for gx := wr[0] + 0.18; gx < wr[1]-0.10; gx += 0.20 {
			bs.galvSteel.AddCylinderBetween([3]float64{gx, winY0, hd + 0.045}, [3]float64{gx, winY1, hd + 0.045}, 0.011, 0.011, 6, false, false)
		}
		bs.galvSteel.AddBox(wr[0], (winY0+winY1)*0.5-0.015, hd+0.035, wr[1], (winY0+winY1)*0.5+0.015, hd+0.055)
	}

	// Roof-mounted HVAC condenser box + fan shroud.
	hvacX := hw*0.46 + rng.RangeF(-0.15, 0.15)
	bs.galvSteel.AddBox(hvacX-0.46, roofY+0.14, -0.44, hvacX+0.46, roofY+0.46, 0.44)
	bs.rubber.AddCylinderBetween([3]float64{hvacX, roofY + 0.46, 0}, [3]float64{hvacX, roofY + 0.50, 0}, 0.26, 0.26, 14, false, true)

	// Safety yellow corner bumper accents & electrical panel on right end wall.
	bs.yellowPaint.AddBox(-hw-0.01, floorY, -hd-0.01, -hw+0.14, floorY+0.42, -hd+0.14)
	bs.yellowPaint.AddBox(hw-0.14, floorY, hd-0.14, hw+0.01, floorY+0.42, hd+0.01)
	bs.galvSteel.AddBox(hw-0.02, floorY+0.88, -0.32, hw+0.16, floorY+1.52, 0.32)
	bs.safetyOrg.AddBox(hw+0.15, floorY+1.16, -0.10, hw+0.18, floorY+1.34, 0.10)
}

// -----------------------------------------------------------------------------
// 6. pipe-trench: Shored utility excavation trench with drainage pipes & walkway
// -----------------------------------------------------------------------------

func wrksBuildPipeTrench(bs *wrksBuilderSet, w, d, h float64, rng *wrksRNG) {
	hw, hd := w*0.5, d*0.5
	trenchHalfZ := hd * 0.44
	wallH := h * 0.72

	// Poured concrete / compacted trench bedding slab & raised side embankments.
	bs.concrete.AddBox(-hw, 0, -hd, hw, 0.16, hd)
	bs.concrete.AddBox(-hw, 0.16, -hd, hw, wallH, -trenchHalfZ)
	bs.concrete.AddBox(-hw, 0.16, trenchHalfZ, hw, wallH, hd)

	// Galvanized steel trench-shoring box panels lining both vertical trench walls.
	panelT := 0.08
	bs.galvSteel.AddBox(-hw*0.92, 0.16, -trenchHalfZ, hw*0.92, wallH+0.18, -trenchHalfZ+panelT)
	bs.galvSteel.AddBox(-hw*0.92, 0.16, trenchHalfZ-panelT, hw*0.92, wallH+0.18, trenchHalfZ)

	// Adjustable hydraulic trench-shoring spreader struts across the excavation.
	for _, sx := range []float64{-hw * 0.68, 0, hw * 0.68} {
		for _, sy := range []float64{wallH * 0.48, wallH * 0.88} {
			bs.yellowPaint.AddCylinderBetween(
				[3]float64{sx, sy, -trenchHalfZ + panelT},
				[3]float64{sx, sy, trenchHalfZ - panelT},
				0.048, 0.048, 10, true, true,
			)
			// Center screw collar.
			bs.galvSteel.AddCylinderBetween(
				[3]float64{sx, sy, -0.14},
				[3]float64{sx, sy, 0.14},
				0.068, 0.068, 10, true, true,
			)
		}
		// Vertical walers.
		bs.galvSteel.AddBox(sx-0.06, 0.16, -trenchHalfZ+panelT, sx+0.06, wallH+0.20, -trenchHalfZ+panelT+0.06)
		bs.galvSteel.AddBox(sx-0.06, 0.16, trenchHalfZ-panelT-0.06, sx+0.06, wallH+0.20, trenchHalfZ-panelT)
	}

	// Main large-diameter hollow concrete utility pipe with flared bell joints on timber cradles.
	pipeR := 0.28
	pipeY := 0.16 + 0.08 + pipeR
	for _, cx := range []float64{-hw * 0.60, 0, hw * 0.60} {
		bs.plywood.AddBox(cx-0.09, 0.16, -pipeR*1.15, cx+0.09, 0.24, pipeR*1.15)
	}
	bs.concrete.addHollowPipeBetween([3]float64{-hw * 0.94, pipeY, -0.16}, [3]float64{hw * 0.94, pipeY, -0.16}, pipeR, pipeR-0.055, 16)
	// Bell-and-spigot joint collars.
	for _, jx := range []float64{-hw * 0.30, hw * 0.32} {
		bs.concrete.addHollowPipeBetween([3]float64{jx - 0.11, pipeY, -0.16}, [3]float64{jx + 0.11, pipeY, -0.16}, pipeR+0.045, pipeR-0.055, 16)
	}

	// Parallel secondary corrugated steel conduit pipe.
	bs.corrugated.addHollowPipeBetween([3]float64{-hw * 0.94, 0.34, 0.34}, [3]float64{hw * 0.94, 0.34, 0.34}, 0.14, 0.11, 14)

	// Weathered plywood crossing walkway bridge over the trench with safety orange kerbs.
	walkX := rng.RangeF(-0.35, 0.35)
	walkW := 1.05
	bs.plywood.AddBox(walkX-walkW*0.5, wallH, -trenchHalfZ-0.36, walkX+walkW*0.5, wallH+0.07, trenchHalfZ+0.36)
	bs.safetyOrg.AddBox(walkX-walkW*0.5, wallH+0.07, -trenchHalfZ-0.34, walkX-walkW*0.5+0.06, wallH+0.15, trenchHalfZ+0.34)
	bs.safetyOrg.AddBox(walkX+walkW*0.5-0.06, wallH+0.07, -trenchHalfZ-0.34, walkX+walkW*0.5, wallH+0.15, trenchHalfZ+0.34)
	// Walkway safety handrails.
	for _, sx := range []float64{walkX - walkW*0.48, walkX + walkW*0.48} {
		bs.yellowPaint.AddCylinderBetween([3]float64{sx, wallH + 0.07, -trenchHalfZ - 0.28}, [3]float64{sx, h, -trenchHalfZ - 0.28}, 0.024, 0.024, 8, false, true)
		bs.yellowPaint.AddCylinderBetween([3]float64{sx, wallH + 0.07, trenchHalfZ + 0.28}, [3]float64{sx, h, trenchHalfZ + 0.28}, 0.024, 0.024, 8, false, true)
		bs.yellowPaint.AddCylinderBetween([3]float64{sx, h - 0.03, -trenchHalfZ - 0.28}, [3]float64{sx, h - 0.03, trenchHalfZ + 0.28}, 0.024, 0.024, 8, true, true)
	}

	// Spare corrugated pipe staged on the rear embankment.
	bs.corrugated.addHollowPipeBetween([3]float64{-hw * 0.78, wallH + 0.16, -hd * 0.72}, [3]float64{hw * 0.20, wallH + 0.16, -hd * 0.72}, 0.16, 0.13, 14)
	bs.reflectTape.AddBox(-hw*0.92, wallH+0.04, trenchHalfZ-0.01, -hw*0.48, wallH+0.14, trenchHalfZ+0.01)
}

// -----------------------------------------------------------------------------
// 7. scaffold-frame: Multi-bay modular galvanized steel scaffolding tower
// -----------------------------------------------------------------------------

func wrksBuildScaffoldFrame(bs *wrksBuilderSet, w, d, h float64, rng *wrksRNG) {
	hw, hd := w*0.5, d*0.5
	bays := 2
	tiers := 2
	bayW := (w * 0.92) / float64(bays)
	deckH := (h - 1.12) / float64(tiers)
	poleR := 0.032

	// 3 H-frame vertical standards with timber sole boards & galvanized screw-jack baseplates.
	xCols := make([]float64, bays+1)
	for i := 0; i <= bays; i++ {
		xCols[i] = -hw*0.92 + float64(i)*bayW
	}
	zFront, zBack := hd*0.82, -hd*0.82

	for _, x := range xCols {
		// Timber sole board spanning front-to-back under each frame.
		bs.plywood.AddBox(x-0.14, 0, zBack-0.18, x+0.14, 0.05, zFront+0.18)
		for _, z := range []float64{zBack, zFront} {
			// Baseplate & vertical tubular standard.
			bs.galvSteel.AddBox(x-0.09, 0.05, z-0.09, x+0.09, 0.08, z+0.09)
			bs.galvSteel.AddCylinderBetween([3]float64{x, 0.08, z}, [3]float64{x, h, z}, poleR, poleR, 10, true, true)
		}
		// Horizontal H-frame transoms at each tier + mid-height.
		for t := 1; t <= tiers; t++ {
			ty := float64(t) * deckH
			bs.galvSteel.AddCylinderBetween([3]float64{x, ty, zBack}, [3]float64{x, ty, zFront}, 0.026, 0.026, 8, false, false)
			bs.galvSteel.AddCylinderBetween([3]float64{x, ty - deckH*0.48, zBack}, [3]float64{x, ty - deckH*0.48, zFront}, 0.022, 0.022, 8, false, false)
		}
		// Top guardrail end transoms.
		bs.galvSteel.AddCylinderBetween([3]float64{x, h - 0.06, zBack}, [3]float64{x, h - 0.06, zFront}, 0.024, 0.024, 8, false, false)
		bs.galvSteel.AddCylinderBetween([3]float64{x, h - 0.56, zBack}, [3]float64{x, h - 0.56, zFront}, 0.022, 0.022, 8, false, false)
	}

	// Longitudinal ledgers, X-braces, weathered plywood deck planks, and safety toe-boards.
	for bi := range bays {
		x0, x1 := xCols[bi], xCols[bi+1]
		for t := range tiers {
			yBot := float64(t)*deckH + 0.14
			yTop := float64(t+1) * deckH

			// Front & back diagonal X-braces.
			bs.galvSteel.AddCylinderBetween([3]float64{x0, yBot, zBack}, [3]float64{x1, yTop - 0.08, zBack}, 0.020, 0.020, 8, false, false)
			bs.galvSteel.AddCylinderBetween([3]float64{x1, yBot, zBack}, [3]float64{x0, yTop - 0.08, zBack}, 0.020, 0.020, 8, false, false)
			if t == 0 {
				bs.galvSteel.AddCylinderBetween([3]float64{x0, yBot, zFront}, [3]float64{x1, yTop - 0.08, zFront}, 0.020, 0.020, 8, false, false)
			}

			// Ledgers supporting deck planks.
			bs.galvSteel.AddCylinderBetween([3]float64{x0, yTop, zBack}, [3]float64{x1, yTop, zBack}, 0.026, 0.026, 8, false, false)
			bs.galvSteel.AddCylinderBetween([3]float64{x0, yTop, zFront}, [3]float64{x1, yTop, zFront}, 0.026, 0.026, 8, false, false)

			// 4 weathered plywood walkway planks per bay.
			plankCount := 4
			zSpan := (zFront - zBack - 0.14) / float64(plankCount)
			for pi := range plankCount {
				// Leave an access hatch gap in right bay on tier 0 for the internal ladder.
				if bi == 1 && t == 0 && pi >= 2 {
					continue
				}
				pz0 := zBack + 0.07 + float64(pi)*zSpan + 0.01
				pz1 := pz0 + zSpan - 0.02
				bs.plywood.AddBox(x0+0.03, yTop+0.02, pz0, x1-0.03, yTop+0.075, pz1)
			}

			// Safety yellow kickplates / toe-boards on outer edge.
			bs.yellowPaint.AddBox(x0+0.03, yTop+0.075, zFront-0.04, x1-0.03, yTop+0.24, zFront)
			bs.yellowPaint.AddBox(x0+0.03, yTop+0.075, zBack, x1-0.03, yTop+0.24, zBack+0.04)
		}

		// Top tier safety guardrails (upper & mid rail on front and back).
		for _, gz := range []float64{zBack, zFront} {
			bs.galvSteel.AddCylinderBetween([3]float64{x0, h - 0.06, gz}, [3]float64{x1, h - 0.06, gz}, 0.024, 0.024, 8, false, false)
			bs.galvSteel.AddCylinderBetween([3]float64{x0, h - 0.56, gz}, [3]float64{x1, h - 0.56, gz}, 0.022, 0.022, 8, false, false)
		}
	}

	// Angled internal galvanized access ladder climbing through the right bay.
	ladX0 := xCols[1] + 0.34
	ladX1 := xCols[2] - 0.28
	ladZ := zFront * 0.42
	ladTopY := float64(tiers)*deckH + 0.35
	for _, dz := range []float64{-0.20, 0.20} {
		bs.galvSteel.AddCylinderBetween(
			[3]float64{ladX0, 0.05, ladZ + dz},
			[3]float64{ladX1, ladTopY, ladZ + dz},
			0.020, 0.020, 8, true, true,
		)
	}
	rungs := 14
	for ri := 1; ri <= rungs; ri++ {
		t := float64(ri) / float64(rungs+1)
		rx := ladX0 + (ladX1-ladX0)*t
		ry := 0.05 + (ladTopY-0.05)*t
		bs.galvSteel.AddCylinderBetween([3]float64{rx, ry, ladZ - 0.20}, [3]float64{rx, ry, ladZ + 0.20}, 0.013, 0.013, 8, false, false)
	}

	// High-visibility safety orange foam wraps & reflective tape on lower corner poles.
	for _, x := range []float64{xCols[0], xCols[bays]} {
		bs.safetyOrg.AddCylinderBetween([3]float64{x, 0.20, zFront}, [3]float64{x, 1.45, zFront}, poleR+0.022, poleR+0.022, 10, true, true)
		bs.reflectTape.AddCylinderBetween([3]float64{x, 0.72, zFront}, [3]float64{x, 0.96, zFront}, poleR+0.025, poleR+0.025, 10, false, false)
	}
	_ = rng
}

// -----------------------------------------------------------------------------
// 8. worksite-yard: Assembled construction site yard combining multiple props
// -----------------------------------------------------------------------------

func wrksBuildWorksiteYard(bs *wrksBuilderSet, w, d, h float64, rng *wrksRNG) {
	hw, hd := w*0.5, d*0.5
	slabH := 0.16

	// Poured concrete construction yard apron slab with perimeter Jersey barriers.
	bs.concrete.AddBox(-hw, 0, -hd, hw, slabH, hd)

	// Perimeter precast concrete Jersey barriers along rear & side edges.
	for bx := -hw + 1.2; bx <= hw-1.2; bx += 2.35 {
		bs.concrete.AddBox(bx-1.05, slabH, -hd+0.12, bx+1.05, slabH+0.78, -hd+0.52)
		bs.safetyOrg.AddBox(bx-0.65, slabH+0.68, -hd+0.51, bx+0.65, slabH+0.76, -hd+0.54)
	}

	// 1. Tower crane base anchoring the rear-left corner.
	var crane wrksBuilderSet
	wrksBuildCraneBase(&crane, 4.8, 4.8, h-slabH, rng)
	wrksAppendSet(bs, &crane, [3]float64{-hw * 0.58, slabH, -hd * 0.54}, 0, 0.08, 0, 0.94)

	// 2. Multi-bay scaffold frame rising along the rear-right edge.
	var scaf wrksBuilderSet
	wrksBuildScaffoldFrame(&scaf, 5.2, 1.7, 5.4, rng)
	wrksAppendSet(bs, &scaf, [3]float64{hw * 0.42, slabH, -hd * 0.64}, 0, -0.04, 0, 0.96)

	// 3. Modular porta-cabin site office on the front-left flank.
	var cabin wrksBuilderSet
	wrksBuildPortaCabin(&cabin, 6.2, 3.0, 3.1, rng)
	wrksAppendSet(bs, &cabin, [3]float64{-hw * 0.48, slabH, hd * 0.34}, 0, 0.12, 0, 0.88)

	// 4. Shored utility pipe trench in the foreground-right work zone.
	var trench wrksBuilderSet
	wrksBuildPipeTrench(&trench, 4.8, 3.4, 1.65, rng)
	wrksAppendSet(bs, &trench, [3]float64{hw * 0.46, slabH, hd * 0.40}, 0, -0.06, 0, 0.92)

	// 5. Towable cement mixer parked near center work apron.
	var mixer wrksBuilderSet
	wrksBuildCementMixer(&mixer, 1.5, 2.4, 1.75, rng)
	wrksAppendSet(bs, &mixer, [3]float64{0.45, slabH, -0.40}, 0, -0.58+rng.RangeF(-0.12, 0.12), 0, 1.0)

	// 6. Bundled rebar pallet staged on the center-left laydown area.
	var rebar wrksBuilderSet
	wrksBuildRebarPallet(&rebar, 2.6, 1.4, 0.95, rng)
	wrksAppendSet(bs, &rebar, [3]float64{-0.95, slabH, -2.65}, 0, 0.22, 0, 1.0)

	// 7. Traffic cones & roadwork A-frame barricade cordoning off the trench approach.
	var cones wrksBuilderSet
	wrksBuildTrafficCones(&cones, 3.2, 1.6, 1.15, rng)
	wrksAppendSet(bs, &cones, [3]float64{hw * 0.32, slabH, hd * 0.04}, 0, 0.18, 0, 1.0)
}
