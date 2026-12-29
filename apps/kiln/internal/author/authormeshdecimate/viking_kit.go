package authormeshdecimate

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// VikingKind identifies one of the 8 procedural Norse Viking longhouse, mead hall,
// and runestone prop presets supported by BuildVikingKit.
type VikingKind string

const (
	VikingDragonProw    VikingKind = "dragon-prow"
	VikingMeadTable     VikingKind = "mead-table"
	VikingRunestone     VikingKind = "runestone"
	VikingShieldRack    VikingKind = "shield-rack"
	VikingHearthPit     VikingKind = "hearth-pit"
	VikingTimberGate    VikingKind = "timber-gate"
	VikingWarBanner     VikingKind = "war-banner"
	VikingLonghouseHall VikingKind = "longhouse-hall"

	// DefaultVikingKind is the default prop preset when VikingOptions.Kind is empty.
	DefaultVikingKind VikingKind = VikingDragonProw
	// DefaultVikingSeed is the default deterministic RNG seed.
	DefaultVikingSeed int64 = 1
)

// VikingKinds returns all 8 supported Viking prop kinds in canonical order.
func VikingKinds() []VikingKind {
	return []VikingKind{
		VikingDragonProw,
		VikingMeadTable,
		VikingRunestone,
		VikingShieldRack,
		VikingHearthPit,
		VikingTimberGate,
		VikingWarBanner,
		VikingLonghouseHall,
	}
}

// VikingKindNames returns the canonical string names of all supported Viking prop kinds.
func VikingKindNames() []string {
	kinds := VikingKinds()
	out := make([]string, len(kinds))
	for i, k := range kinds {
		out[i] = string(k)
	}
	return out
}

// VikingOptions configures procedural Norse Viking prop generation.
// Zero Width, Depth, or Height values select the preset's canonical dimensions.
type VikingOptions struct {
	Kind   VikingKind `json:"kind,omitempty"`
	Width  float64    `json:"width,omitempty"`
	Depth  float64    `json:"depth,omitempty"`
	Height float64    `json:"height,omitempty"`
	Seed   int64      `json:"seed,omitempty"`
}

// VikingReport summarizes a generated Viking prop asset.
type VikingReport struct {
	Kind        VikingKind     `json:"kind"`
	Width       float64        `json:"width"`
	Depth       float64        `json:"depth"`
	Height      float64        `json:"height"`
	Seed        int64          `json:"seed"`
	File        string         `json:"file,omitempty"`
	Bytes       int            `json:"bytes,omitempty"`
	Meshes      int            `json:"meshes"`
	Vertices    int            `json:"vertices"`
	Triangles   int            `json:"triangles"`
	Materials   []string       `json:"materials"`
	Bounds      scenecore4.Box `json:"bounds"`
	HasUVs      bool           `json:"hasUVs"`
	HasTangents bool           `json:"hasTangents"`
}

type vkngDims struct {
	width  float64
	depth  float64
	height float64
}

func vkngDefaultDims(kind VikingKind) (vkngDims, bool) {
	switch kind {
	case VikingDragonProw:
		return vkngDims{width: 1.4, depth: 2.6, height: 3.4}, true
	case VikingMeadTable:
		return vkngDims{width: 3.6, depth: 2.4, height: 1.05}, true
	case VikingRunestone:
		return vkngDims{width: 1.7, depth: 1.2, height: 3.2}, true
	case VikingShieldRack:
		return vkngDims{width: 2.6, depth: 1.1, height: 1.85}, true
	case VikingHearthPit:
		return vkngDims{width: 2.8, depth: 2.2, height: 1.9}, true
	case VikingTimberGate:
		return vkngDims{width: 5.2, depth: 1.6, height: 4.4}, true
	case VikingWarBanner:
		return vkngDims{width: 1.35, depth: 0.75, height: 4.2}, true
	case VikingLonghouseHall:
		return vkngDims{width: 14.0, depth: 18.0, height: 5.8}, true
	default:
		return vkngDims{}, false
	}
}

type vkngResolvedOpts struct {
	kind    VikingKind
	width   float64
	depth   float64
	height  float64
	defDims vkngDims
	seed    int64
}

func vkngIsPosFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

func vkngResolveOptions(opts VikingOptions) (vkngResolvedOpts, error) {
	kind := VikingKind(strings.ToLower(strings.TrimSpace(string(opts.Kind))))
	if kind == "" {
		kind = DefaultVikingKind
	}
	defs, ok := vkngDefaultDims(kind)
	if !ok {
		return vkngResolvedOpts{}, fmt.Errorf("author: unsupported viking kind %q (want one of: %s)", opts.Kind, strings.Join(VikingKindNames(), ", "))
	}

	w := opts.Width
	if w == 0 {
		w = defs.width
	} else if !vkngIsPosFinite(w) {
		return vkngResolvedOpts{}, fmt.Errorf("author: viking width must be positive, got %v", opts.Width)
	}

	d := opts.Depth
	if d == 0 {
		d = defs.depth
	} else if !vkngIsPosFinite(d) {
		return vkngResolvedOpts{}, fmt.Errorf("author: viking depth must be positive, got %v", opts.Depth)
	}

	h := opts.Height
	if h == 0 {
		h = defs.height
	} else if !vkngIsPosFinite(h) {
		return vkngResolvedOpts{}, fmt.Errorf("author: viking height must be positive, got %v", opts.Height)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultVikingSeed
	}

	return vkngResolvedOpts{
		kind:    kind,
		width:   w,
		depth:   d,
		height:  h,
		defDims: defs,
		seed:    seed,
	}, nil
}

// vkngRNG is a deterministic xorshift64* PRNG for Viking prop variations.
type vkngRNG struct {
	state uint64
}

func vkngNewRNG(seed int64) *vkngRNG {
	s := uint64(seed) ^ 0x56494b494e473031
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	r := &vkngRNG{state: s}
	r.NextU64()
	r.NextU64()
	return r
}

func (r *vkngRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *vkngRNG) Unit() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *vkngRNG) RangeF(lo, hi float64) float64 {
	return lo + r.Unit()*(hi-lo)
}

// vkngMeshBuilder accumulates indexed triangle geometry for a single PBR material slot.
type vkngMeshBuilder struct {
	pos []math3d.Vec3
	nrm []math3d.Vec3
	uv  []math3d.Vec2
	idx []uint32
}

type vkngBuilderSet struct {
	tarredOak  vkngMeshBuilder
	carvedWood vkngMeshBuilder
	granite    vkngMeshBuilder
	iron       vkngMeshBuilder
	bronze     vkngMeshBuilder
	crimson    vkngMeshBuilder
	ochre      vkngMeshBuilder
	wool       vkngMeshBuilder
	embers     vkngMeshBuilder
}

func (bs *vkngBuilderSet) AllBuilders() []*vkngMeshBuilder {
	return []*vkngMeshBuilder{
		&bs.tarredOak,
		&bs.carvedWood,
		&bs.granite,
		&bs.iron,
		&bs.bronze,
		&bs.crimson,
		&bs.ochre,
		&bs.wool,
		&bs.embers,
	}
}

func vkngVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func vkngVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func vkngVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func vkngVecDot(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func vkngVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func vkngVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func vkngVecNorm(a [3]float64) [3]float64 {
	l := vkngVecLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func vkngToVec3(a [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(a[0]), Y: float32(a[1]), Z: float32(a[2])}
}

func vkngRotEuler(p [3]float64, rx, ry, rz float64) [3]float64 {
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

func (b *vkngMeshBuilder) AddTri(a, c, d [3]float64, uvScale float64) {
	e1 := vkngVecSub(c, a)
	e2 := vkngVecSub(d, a)
	n := vkngVecCross(e1, e2)
	if vkngVecLen(n) < 1e-12 {
		return
	}
	n = vkngVecNorm(n)
	ax := math.Abs(n[0])
	ay := math.Abs(n[1])
	az := math.Abs(n[2])
	projUV := func(p [3]float64) math3d.Vec2 {
		if ay >= ax && ay >= az {
			return math3d.Vec2{X: float32(p[0] * uvScale), Y: float32(p[2] * uvScale)}
		}
		if ax >= az {
			return math3d.Vec2{X: float32(p[2] * uvScale), Y: float32(p[1] * uvScale)}
		}
		return math3d.Vec2{X: float32(p[0] * uvScale), Y: float32(p[1] * uvScale)}
	}
	base := uint32(len(b.pos))
	nv := vkngToVec3(n)
	b.pos = append(b.pos, vkngToVec3(a), vkngToVec3(c), vkngToVec3(d))
	b.nrm = append(b.nrm, nv, nv, nv)
	b.uv = append(b.uv, projUV(a), projUV(c), projUV(d))
	b.idx = append(b.idx, base, base+1, base+2)
}

func (b *vkngMeshBuilder) AddQuad(p0, p1, p2, p3 [3]float64, uvScale float64) {
	e1 := vkngVecSub(p1, p0)
	e2 := vkngVecSub(p3, p0)
	n := vkngVecCross(e1, e2)
	if vkngVecLen(n) < 1e-12 {
		return
	}
	n = vkngVecNorm(n)
	uLen := vkngVecLen(e1) * uvScale
	vLen := vkngVecLen(e2) * uvScale
	if uLen < 1e-4 {
		uLen = 1
	}
	if vLen < 1e-4 {
		vLen = 1
	}
	base := uint32(len(b.pos))
	nv := vkngToVec3(n)
	b.pos = append(b.pos, vkngToVec3(p0), vkngToVec3(p1), vkngToVec3(p2), vkngToVec3(p3))
	b.nrm = append(b.nrm, nv, nv, nv, nv)
	b.uv = append(b.uv,
		math3d.Vec2{X: 0, Y: 0},
		math3d.Vec2{X: float32(uLen), Y: 0},
		math3d.Vec2{X: float32(uLen), Y: float32(vLen)},
		math3d.Vec2{X: 0, Y: float32(vLen)},
	)
	b.idx = append(b.idx, base, base+1, base+2, base, base+2, base+3)
}

func (b *vkngMeshBuilder) AddBox(x0, y0, z0, x1, y1, z1 float64) {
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

func (b *vkngMeshBuilder) AddRotatedBox(center [3]float64, sx, sy, sz, rx, ry, rz float64) {
	if sx < 1e-6 || sy < 1e-6 || sz < 1e-6 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	xf := func(lx, ly, lz float64) [3]float64 {
		return vkngVecAdd(center, vkngRotEuler([3]float64{lx, ly, lz}, rx, ry, rz))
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

func (b *vkngMeshBuilder) AddFrustumBox(x0, y0, z0, x1, y1, z1, topScaleX, topScaleZ float64) {
	cx := 0.5 * (x0 + x1)
	cz := 0.5 * (z0 + z1)
	hx := 0.5 * math.Abs(x1-x0)
	hz := 0.5 * math.Abs(z1-z0)
	thx := hx * topScaleX
	thz := hz * topScaleZ

	b00 := [3]float64{cx - hx, y0, cz - hz}
	b10 := [3]float64{cx + hx, y0, cz - hz}
	b11 := [3]float64{cx + hx, y0, cz + hz}
	b01 := [3]float64{cx - hx, y0, cz + hz}

	t00 := [3]float64{cx - thx, y1, cz - thz}
	t10 := [3]float64{cx + thx, y1, cz - thz}
	t11 := [3]float64{cx + thx, y1, cz + thz}
	t01 := [3]float64{cx - thx, y1, cz + thz}

	b.AddQuad(b01, b11, t11, t01, 1.0) // +Z
	b.AddQuad(b10, b00, t00, t10, 1.0) // -Z
	b.AddQuad(b11, b10, t10, t11, 1.0) // +X
	b.AddQuad(b00, b01, t01, t00, 1.0) // -X
	b.AddQuad(t01, t11, t10, t00, 1.0) // +Y
	b.AddQuad(b00, b10, b11, b01, 1.0) // -Y
}

func (b *vkngMeshBuilder) AddCylinder(cx, y0, cz, rBot, rTop, height float64, segs int, capBot, capTop bool) {
	if segs < 3 || height <= 1e-6 || (rBot <= 1e-6 && rTop <= 1e-6) {
		return
	}
	y1 := y0 + height
	dr := rBot - rTop
	for i := range segs {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		p00 := [3]float64{cx + rBot*c0, y0, cz + rBot*s0}
		p10 := [3]float64{cx + rBot*c1, y0, cz + rBot*s1}
		p11 := [3]float64{cx + rTop*c1, y1, cz + rTop*s1}
		p01 := [3]float64{cx + rTop*c0, y1, cz + rTop*s0}

		n0 := vkngVecNorm([3]float64{c0 * height, dr, s0 * height})
		n1 := vkngVecNorm([3]float64{c1 * height, dr, s1 * height})
		u0 := float32(float64(i) / float64(segs))
		u1 := float32(float64(i+1) / float64(segs))
		v1 := float32(height)

		if rTop <= 1e-6 {
			base := uint32(len(b.pos))
			b.pos = append(b.pos, vkngToVec3(p00), vkngToVec3(p10), vkngToVec3(p01))
			b.nrm = append(b.nrm, vkngToVec3(n0), vkngToVec3(n1), vkngToVec3(vkngVecNorm(vkngVecAdd(n0, n1))))
			b.uv = append(b.uv, math3d.Vec2{X: u0, Y: 0}, math3d.Vec2{X: u1, Y: 0}, math3d.Vec2{X: 0.5 * (u0 + u1), Y: v1})
			b.idx = append(b.idx, base, base+2, base+1)
		} else if rBot <= 1e-6 {
			base := uint32(len(b.pos))
			b.pos = append(b.pos, vkngToVec3(p00), vkngToVec3(p11), vkngToVec3(p01))
			b.nrm = append(b.nrm, vkngToVec3(vkngVecNorm(vkngVecAdd(n0, n1))), vkngToVec3(n1), vkngToVec3(n0))
			b.uv = append(b.uv, math3d.Vec2{X: 0.5 * (u0 + u1), Y: 0}, math3d.Vec2{X: u1, Y: v1}, math3d.Vec2{X: u0, Y: v1})
			b.idx = append(b.idx, base, base+2, base+1)
		} else {
			base := uint32(len(b.pos))
			b.pos = append(b.pos, vkngToVec3(p00), vkngToVec3(p01), vkngToVec3(p11), vkngToVec3(p10))
			b.nrm = append(b.nrm, vkngToVec3(n0), vkngToVec3(n0), vkngToVec3(n1), vkngToVec3(n1))
			b.uv = append(b.uv,
				math3d.Vec2{X: u0, Y: 0},
				math3d.Vec2{X: u0, Y: v1},
				math3d.Vec2{X: u1, Y: v1},
				math3d.Vec2{X: u1, Y: 0},
			)
			b.idx = append(b.idx, base, base+1, base+2, base, base+2, base+3)
		}

		if capTop && rTop > 1e-6 {
			b.AddTri([3]float64{cx, y1, cz}, p11, p01, 1.0)
		}
		if capBot && rBot > 1e-6 {
			b.AddTri([3]float64{cx, y0, cz}, p00, p10, 1.0)
		}
	}
}

func (b *vkngMeshBuilder) AddTubeBetween(p0, p1 [3]float64, r0, r1 float64, segs int, capped bool) {
	axis := vkngVecSub(p1, p0)
	length := vkngVecLen(axis)
	if segs < 3 || length < 1e-6 || (r0 <= 1e-6 && r1 <= 1e-6) {
		return
	}
	dir := vkngVecScale(axis, 1.0/length)
	up := [3]float64{0, 1, 0}
	if math.Abs(vkngVecDot(dir, up)) > 0.94 {
		up = [3]float64{1, 0, 0}
	}
	uAxis := vkngVecNorm(vkngVecCross(up, dir))
	vAxis := vkngVecNorm(vkngVecCross(dir, uAxis))

	ringPt := func(center [3]float64, r, ang float64) ([3]float64, [3]float64) {
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := vkngVecAdd(vkngVecScale(uAxis, ca), vkngVecScale(vAxis, sa))
		return vkngVecAdd(center, vkngVecScale(radial, r)), radial
	}

	for i := range segs {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		q00, n0 := ringPt(p0, r0, a0)
		q10, n1 := ringPt(p0, r0, a1)
		q11, _ := ringPt(p1, r1, a1)
		q01, _ := ringPt(p1, r1, a0)

		u0 := float32(float64(i) / float64(segs))
		u1 := float32(float64(i+1) / float64(segs))
		vl := float32(length)
		base := uint32(len(b.pos))
		b.pos = append(b.pos, vkngToVec3(q00), vkngToVec3(q10), vkngToVec3(q11), vkngToVec3(q01))
		b.nrm = append(b.nrm, vkngToVec3(n0), vkngToVec3(n1), vkngToVec3(n1), vkngToVec3(n0))
		b.uv = append(b.uv,
			math3d.Vec2{X: u0, Y: 0},
			math3d.Vec2{X: u1, Y: 0},
			math3d.Vec2{X: u1, Y: vl},
			math3d.Vec2{X: u0, Y: vl},
		)
		b.idx = append(b.idx, base, base+1, base+2, base, base+2, base+3)

		if capped && r0 > 1e-6 {
			b.AddTri(p0, q10, q00, 1.0)
		}
		if capped && r1 > 1e-6 {
			b.AddTri(p1, q01, q11, 1.0)
		}
	}
}

func (b *vkngMeshBuilder) AddBeamBetween(p0, p1 [3]float64, w, h float64) {
	axis := vkngVecSub(p1, p0)
	length := vkngVecLen(axis)
	if length < 1e-6 || w < 1e-6 || h < 1e-6 {
		return
	}
	dir := vkngVecScale(axis, 1.0/length)
	up := [3]float64{0, 1, 0}
	if math.Abs(vkngVecDot(dir, up)) > 0.95 {
		up = [3]float64{1, 0, 0}
	}
	uAxis := vkngVecScale(vkngVecNorm(vkngVecCross(up, dir)), w*0.5)
	vAxis := vkngVecScale(vkngVecNorm(vkngVecCross(dir, uAxis)), h*0.5)

	c0 := func(su, sv float64) [3]float64 {
		return vkngVecAdd(p0, vkngVecAdd(vkngVecScale(uAxis, su), vkngVecScale(vAxis, sv)))
	}
	c1 := func(su, sv float64) [3]float64 {
		return vkngVecAdd(p1, vkngVecAdd(vkngVecScale(uAxis, su), vkngVecScale(vAxis, sv)))
	}

	a00, a10, a11, a01 := c0(-1, -1), c0(1, -1), c0(1, 1), c0(-1, 1)
	b00, b10, b11, b01 := c1(-1, -1), c1(1, -1), c1(1, 1), c1(-1, 1)

	b.AddQuad(a00, a10, b10, b00, 1.0)
	b.AddQuad(a10, a11, b11, b10, 1.0)
	b.AddQuad(a11, a01, b01, b11, 1.0)
	b.AddQuad(a01, a00, b00, b01, 1.0)
	b.AddQuad(a00, a01, a11, a10, 1.0)
	b.AddQuad(b00, b10, b11, b01, 1.0)
}

func (b *vkngMeshBuilder) AddEllipsoid(center [3]float64, rx, ry, rz float64, stacks, slices int) {
	if stacks < 3 || slices < 4 || rx <= 0 || ry <= 0 || rz <= 0 {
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
		return vkngVecNorm([3]float64{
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
				base := uint32(len(b.pos))
				b.pos = append(b.pos, vkngToVec3(p00), vkngToVec3(p01), vkngToVec3(p11), vkngToVec3(p10))
				b.nrm = append(b.nrm,
					vkngToVec3(nrm(phi0, th0)),
					vkngToVec3(nrm(phi0, th1)),
					vkngToVec3(nrm(phi1, th1)),
					vkngToVec3(nrm(phi1, th0)),
				)
				b.uv = append(b.uv,
					math3d.Vec2{X: u0, Y: v0},
					math3d.Vec2{X: u1, Y: v0},
					math3d.Vec2{X: u1, Y: v1},
					math3d.Vec2{X: u0, Y: v1},
				)
				b.idx = append(b.idx, base, base+1, base+2, base, base+2, base+3)
			}
		}
	}
}

func (b *vkngMeshBuilder) AddTorus(center [3]float64, majorR, minorR float64, majorSegs, minorSegs int, rx, ry, rz float64) {
	if majorSegs < 6 || minorSegs < 4 || majorR <= 0 || minorR <= 0 {
		return
	}
	ptAndNrm := func(u, v float64) ([3]float64, [3]float64) {
		cu, su := math.Cos(u), math.Sin(u)
		cv, sv := math.Cos(v), math.Sin(v)
		r := majorR + minorR*cv
		lp := [3]float64{r * cu, minorR * sv, r * su}
		ln := [3]float64{cv * cu, sv, cv * su}
		p := vkngVecAdd(center, vkngRotEuler(lp, rx, ry, rz))
		n := vkngVecNorm(vkngRotEuler(ln, rx, ry, rz))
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
			b.pos = append(b.pos, vkngToVec3(p00), vkngToVec3(p01), vkngToVec3(p11), vkngToVec3(p10))
			b.nrm = append(b.nrm, vkngToVec3(n00), vkngToVec3(n01), vkngToVec3(n11), vkngToVec3(n10))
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

func (b *vkngMeshBuilder) ScaleShift(sx, sy, sz, dy float64) {
	for i := range b.pos {
		b.pos[i].X = float32(float64(b.pos[i].X) * sx)
		b.pos[i].Y = float32(float64(b.pos[i].Y)*sy + dy)
		b.pos[i].Z = float32(float64(b.pos[i].Z) * sz)
	}
	if sx != 1 || sy != 1 || sz != 1 {
		invX, invY, invZ := 1.0/sx, 1.0/sy, 1.0/sz
		for i := range b.nrm {
			n := vkngVecNorm([3]float64{
				float64(b.nrm[i].X) * invX,
				float64(b.nrm[i].Y) * invY,
				float64(b.nrm[i].Z) * invZ,
			})
			b.nrm[i] = vkngToVec3(n)
		}
	}
}

func (b *vkngMeshBuilder) InternalAppendFrom(src *vkngMeshBuilder, offset [3]float64, rx, ry, rz, scale float64) {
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
		pr := vkngVecAdd(offset, vkngRotEuler(p, rx, ry, rz))
		n := [3]float64{
			float64(src.nrm[i].X),
			float64(src.nrm[i].Y),
			float64(src.nrm[i].Z),
		}
		nr := vkngVecNorm(vkngRotEuler(n, rx, ry, rz))
		b.pos = append(b.pos, vkngToVec3(pr))
		b.nrm = append(b.nrm, vkngToVec3(nr))
		b.uv = append(b.uv, src.uv[i])
	}
	for _, idx := range src.idx {
		b.idx = append(b.idx, base+idx)
	}
}

func vkngAppendSet(dst, src *vkngBuilderSet, offset [3]float64, rx, ry, rz, scale float64) {
	dstAll := dst.AllBuilders()
	srcAll := src.AllBuilders()
	for i := range dstAll {
		dstAll[i].InternalAppendFrom(srcAll[i], offset, rx, ry, rz, scale)
	}
}

func vkngSetBoundsY(bs *vkngBuilderSet) (float64, float64) {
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

// vkngComputeTangents populates unit-length glTF-convention tangents on m.
func vkngComputeTangents(m *render3d.Mesh) {
	if n := len(m.Positions); n > 0 && len(m.Normals) == n && len(m.UVs) == n && authorcore.GenerateGLTFAwareTangents(m) == nil {
		return
	}
	n := len(m.Positions)
	if n == 0 || len(m.UVs) != n || len(m.Normals) != n {
		return
	}
	tan1 := make([][3]float64, n)
	tan2 := make([][3]float64, n)

	for i := 0; i+2 < len(m.Indices); i += 3 {
		i0, i1, i2 := m.Indices[i], m.Indices[i+1], m.Indices[i+2]
		if int(i0) >= n || int(i1) >= n || int(i2) >= n {
			continue
		}
		p0, p1, p2 := m.Positions[i0], m.Positions[i1], m.Positions[i2]
		uv0, uv1, uv2 := m.UVs[i0], m.UVs[i1], m.UVs[i2]

		x1, y1, z1 := float64(p1.X-p0.X), float64(p1.Y-p0.Y), float64(p1.Z-p0.Z)
		x2, y2, z2 := float64(p2.X-p0.X), float64(p2.Y-p0.Y), float64(p2.Z-p0.Z)
		s1, t1 := float64(uv1.X-uv0.X), float64(uv1.Y-uv0.Y)
		s2, t2 := float64(uv2.X-uv0.X), float64(uv2.Y-uv0.Y)

		det := s1*t2 - s2*t1
		if math.Abs(det) < 1e-12 {
			continue
		}
		r := 1.0 / det
		sdir := [3]float64{(t2*x1 - t1*x2) * r, (t2*y1 - t1*y2) * r, (t2*z1 - t1*z2) * r}
		tdir := [3]float64{(s1*x2 - s2*x1) * r, (s1*y2 - s2*y1) * r, (s1*z2 - s2*z1) * r}

		for _, vi := range []uint32{i0, i1, i2} {
			tan1[vi] = vkngVecAdd(tan1[vi], sdir)
			tan2[vi] = vkngVecAdd(tan2[vi], tdir)
		}
	}

	m.Tangents = make([]math3d.Vec4, n)
	for i := range n {
		nrm := vkngVecNorm([3]float64{float64(m.Normals[i].X), float64(m.Normals[i].Y), float64(m.Normals[i].Z)})
		t := tan1[i]
		// Gram-Schmidt orthogonalize
		t = vkngVecSub(t, vkngVecScale(nrm, vkngVecDot(nrm, t)))
		if vkngVecLen(t) < 1e-8 {
			ref := [3]float64{1, 0, 0}
			if math.Abs(vkngVecDot(nrm, ref)) > 0.9 {
				ref = [3]float64{0, 0, 1}
			}
			t = vkngVecNorm(vkngVecCross(ref, nrm))
			m.Tangents[i] = math3d.Vec4{X: float32(t[0]), Y: float32(t[1]), Z: float32(t[2]), W: 1}
			continue
		}
		t = vkngVecNorm(t)
		w := float32(1)
		if vkngVecDot(vkngVecCross(nrm, t), tan2[i]) < 0 {
			w = -1
		}
		m.Tangents[i] = math3d.Vec4{X: float32(t[0]), Y: float32(t[1]), Z: float32(t[2]), W: w}
	}
}

// BuildVikingKit generates a deterministic procedural Norse Viking longhouse, mead hall,
// or runestone prop aligned flush to y = 0 with clean UVs, outward unit normals,
// tangents, and multi-material PBR slots.
func BuildVikingKit(opts VikingOptions) (*scenemodel.Built, VikingReport, error) {
	norm, err := vkngResolveOptions(opts)
	if err != nil {
		return nil, VikingReport{}, err
	}

	rng := vkngNewRNG(norm.seed)
	var bs vkngBuilderSet

	switch norm.kind {
	case VikingDragonProw:
		vkngBuildDragonProw(&bs, norm.defDims.width, norm.defDims.depth, norm.defDims.height, rng)
	case VikingMeadTable:
		vkngBuildMeadTable(&bs, norm.defDims.width, norm.defDims.depth, norm.defDims.height, rng)
	case VikingRunestone:
		vkngBuildRunestone(&bs, norm.defDims.width, norm.defDims.depth, norm.defDims.height, rng)
	case VikingShieldRack:
		vkngBuildShieldRack(&bs, norm.defDims.width, norm.defDims.depth, norm.defDims.height, rng)
	case VikingHearthPit:
		vkngBuildHearthPit(&bs, norm.defDims.width, norm.defDims.depth, norm.defDims.height, rng)
	case VikingTimberGate:
		vkngBuildTimberGate(&bs, norm.defDims.width, norm.defDims.depth, norm.defDims.height, rng)
	case VikingWarBanner:
		vkngBuildWarBanner(&bs, norm.defDims.width, norm.defDims.depth, norm.defDims.height, rng)
	case VikingLonghouseHall:
		vkngBuildLonghouseHall(&bs, norm.defDims.width, norm.defDims.depth, norm.defDims.height, rng)
	}

	sx := norm.width / norm.defDims.width
	sy := norm.height / norm.defDims.height
	sz := norm.depth / norm.defDims.depth

	minY, _ := vkngSetBoundsY(&bs)
	dy := 0.0
	if !math.IsInf(minY, 0) {
		dy = -minY * sy
	}
	for _, b := range bs.AllBuilders() {
		b.ScaleShift(sx, sy, sz, dy)
	}

	type vkngMatSlot struct {
		name        string
		builder     *vkngMeshBuilder
		color       math3d.Vec4
		roughness   float32
		metallic    float32
		emissive    math3d.Vec3
		doubleSided bool
	}

	slots := []vkngMatSlot{
		{
			name:      "tarred_oak_timber",
			builder:   &bs.tarredOak,
			color:     math3d.Vec4{X: 0.16, Y: 0.11, Z: 0.08, W: 1.0},
			roughness: 0.78,
			metallic:  0.02,
		},
		{
			name:      "carved_oak_wood",
			builder:   &bs.carvedWood,
			color:     math3d.Vec4{X: 0.42, Y: 0.28, Z: 0.16, W: 1.0},
			roughness: 0.68,
			metallic:  0.02,
		},
		{
			name:      "weathered_granite",
			builder:   &bs.granite,
			color:     math3d.Vec4{X: 0.38, Y: 0.39, Z: 0.37, W: 1.0},
			roughness: 0.86,
			metallic:  0.00,
		},
		{
			name:      "hammered_iron",
			builder:   &bs.iron,
			color:     math3d.Vec4{X: 0.22, Y: 0.23, Z: 0.25, W: 1.0},
			roughness: 0.42,
			metallic:  0.88,
		},
		{
			name:      "aged_bronze",
			builder:   &bs.bronze,
			color:     math3d.Vec4{X: 0.66, Y: 0.49, Z: 0.24, W: 1.0},
			roughness: 0.32,
			metallic:  0.90,
		},
		{
			name:      "shield_crimson",
			builder:   &bs.crimson,
			color:     math3d.Vec4{X: 0.56, Y: 0.12, Z: 0.10, W: 1.0},
			roughness: 0.58,
			metallic:  0.04,
		},
		{
			name:      "shield_ochre",
			builder:   &bs.ochre,
			color:     math3d.Vec4{X: 0.76, Y: 0.56, Z: 0.16, W: 1.0},
			roughness: 0.56,
			metallic:  0.04,
		},
		{
			name:        "woven_wool_banner",
			builder:     &bs.wool,
			color:       math3d.Vec4{X: 0.48, Y: 0.10, Z: 0.11, W: 1.0},
			roughness:   0.92,
			metallic:    0.00,
			doubleSided: true,
		},
		{
			name:      "hearth_embers",
			builder:   &bs.embers,
			color:     math3d.Vec4{X: 0.95, Y: 0.32, Z: 0.06, W: 1.0},
			roughness: 0.45,
			metallic:  0.00,
			emissive:  math3d.Vec3{X: 3.60, Y: 1.05, Z: 0.18},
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
		vkngComputeTangents(&mesh)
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
			Name:        sl.name,
			BaseColor:   sl.color,
			Roughness:   sl.roughness,
			Metallic:    sl.metallic,
			Emissive:    sl.emissive,
			DoubleSided: sl.doubleSided,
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
		return nil, VikingReport{}, fmt.Errorf("author: viking %q produced no geometry", norm.kind)
	}

	nodeName := "viking_" + strings.ReplaceAll(string(norm.kind), "-", "_")
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, VikingReport{}, err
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

	report := VikingReport{
		Kind:        norm.kind,
		Width:       bounds.Max[0] - bounds.Min[0],
		Depth:       bounds.Max[2] - bounds.Min[2],
		Height:      bounds.Max[1] - bounds.Min[1],
		Seed:        norm.seed,
		Meshes:      len(parts),
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Materials:   usedMats,
		Bounds:      bounds,
		HasUVs:      hasUVs,
		HasTangents: hasTangents,
	}
	return built, report, nil
}

// WriteVikingGLB builds the requested Viking prop and writes it as a binary glTF (.glb) file.
func WriteVikingGLB(path string, opts VikingOptions) (VikingReport, error) {
	if strings.TrimSpace(path) == "" {
		return VikingReport{}, fmt.Errorf("author: viking output path is empty")
	}
	built, report, err := BuildVikingKit(opts)
	if err != nil {
		return VikingReport{}, err
	}
	glbBytes, glbReport, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return VikingReport{}, fmt.Errorf("author: export viking GLB: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return VikingReport{}, err
	}
	if err := os.WriteFile(path, glbBytes, 0o644); err != nil {
		return VikingReport{}, err
	}
	report.File = path
	report.Bytes = len(glbBytes)
	report.Meshes = glbReport.Meshes
	return report, nil
}

// -----------------------------------------------------------------------------
// Prop 1: dragon-prow — Carved Norse longship / gable dragon figurehead
// -----------------------------------------------------------------------------

func vkngBuildDragonProw(bs *vkngBuilderSet, w, d, h float64, rng *vkngRNG) {
	// Stepped weathered granite plinth and tarred oak keel cradle.
	bs.granite.AddFrustumBox(-w*0.42, 0, -d*0.42, w*0.42, 0.24, d*0.36, 0.92, 0.92)
	bs.tarredOak.AddBox(-w*0.30, 0.24, -d*0.36, w*0.30, 0.44, d*0.28)
	// Iron anchor straps pinning the stempost base.
	for _, zOff := range []float64{-d * 0.22, d * 0.14} {
		bs.iron.AddBox(-w*0.32, 0.24, zOff-0.05, w*0.32, 0.46, zOff+0.05)
	}

	// Curved sweeping stempost & dragon neck using segmented spline spine.
	neckSegs := 14
	spinePts := make([][3]float64, neckSegs+1)
	archCurve := rng.RangeF(-0.06, 0.06)
	for i := 0; i <= neckSegs; i++ {
		t := float64(i) / float64(neckSegs)
		y := 0.42 + t*(h*0.72)
		// S-curve: sweeps forward (+Z), then arches back slightly, then thrusts forward at the head.
		z := -d*0.24 + math.Sin(t*math.Pi*0.85)*d*0.46 + math.Sin(t*math.Pi*1.7)*(0.12+archCurve)
		spinePts[i] = [3]float64{0, y, z}
	}

	for i := range neckSegs {
		t := float64(i) / float64(neckSegs)
		r0 := 0.24*(1.0-t*0.48) + 0.06
		r1 := 0.24*(1.0-(t+1.0/float64(neckSegs))*0.48) + 0.06
		bs.tarredOak.AddTubeBetween(spinePts[i], spinePts[i+1], r0, r1, 10, true)

		// Carved bronze-accented cheek scrollwork plates along mid-neck.
		if i >= 2 && i <= neckSegs-2 && i%2 == 0 {
			mid := vkngVecScale(vkngVecAdd(spinePts[i], spinePts[i+1]), 0.5)
			for _, side := range []float64{-1, 1} {
				bs.carvedWood.AddRotatedBox(
					[3]float64{side * (r0 + 0.03), mid[1], mid[2]},
					0.06, 0.18, 0.22, 0.25, side*0.18, 0,
				)
				bs.bronze.AddEllipsoid([3]float64{side * (r0 + 0.06), mid[1], mid[2]}, 0.025, 0.025, 0.025, 5, 8)
			}
		}

		// Swept dorsal spine crest plates along the back (-Z) edge of the neck.
		if i >= 1 {
			p := spinePts[i]
			crestTip := [3]float64{0, p[1] + 0.08, p[2] - r0 - 0.16*(1.0-t*0.3)}
			bs.carvedWood.AddBeamBetween([3]float64{0, p[1] - 0.04, p[2] - r0*0.6}, crestTip, 0.07, 0.10)
			if i%3 == 0 {
				bs.bronze.AddEllipsoid(crestTip, 0.035, 0.04, 0.04, 5, 8)
			}
		}
	}

	// Bronze collar rings wrapping the upper neck.
	collarPt := spinePts[neckSegs-2]
	bs.bronze.AddTorus(collarPt, 0.18, 0.035, 16, 8, 0.32, 0, 0)
	bs.iron.AddTorus(spinePts[neckSegs-4], 0.21, 0.03, 16, 8, 0.22, 0, 0)

	// Carved snarling dragon head at top of spine.
	headBase := spinePts[neckSegs]
	// Cranium
	bs.carvedWood.AddEllipsoid([3]float64{0, headBase[1] + 0.08, headBase[2] + 0.14}, 0.24, 0.22, 0.34, 8, 12)
	// Upper snout & curled nose crest
	bs.carvedWood.AddRotatedBox([3]float64{0, headBase[1] + 0.14, headBase[2] + 0.48}, 0.24, 0.18, 0.46, -0.10, 0, 0)
	bs.tarredOak.AddTorus([3]float64{0, headBase[1] + 0.24, headBase[2] + 0.68}, 0.09, 0.035, 12, 6, 0, math.Pi/2, 0)
	// Open lower jaw angled downward
	bs.carvedWood.AddRotatedBox([3]float64{0, headBase[1] - 0.12, headBase[2] + 0.42}, 0.20, 0.12, 0.44, 0.32, 0, 0)
	// Crimson carved tongue / throat interior
	bs.crimson.AddRotatedBox([3]float64{0, headBase[1] - 0.03, headBase[2] + 0.42}, 0.10, 0.05, 0.32, 0.14, 0, 0)

	// Upper & lower carved fangs (bronze-tipped ivory/ochre).
	for _, side := range []float64{-1, 1} {
		// Upper canine fangs
		bs.ochre.AddCylinder(side*0.09, headBase[1]-0.04, headBase[2]+0.58, 0.012, 0.032, 0.13, 6, true, true)
		bs.ochre.AddCylinder(side*0.08, headBase[1]-0.01, headBase[2]+0.44, 0.010, 0.025, 0.10, 6, true, true)
		// Lower fangs
		bs.ochre.AddCylinder(side*0.075, headBase[1]-0.10, headBase[2]+0.52, 0.024, 0.008, 0.10, 6, true, true)
		// Fierce brow ridges & bronze eyes
		bs.tarredOak.AddRotatedBox([3]float64{side * 0.19, headBase[1] + 0.24, headBase[2] + 0.20}, 0.10, 0.09, 0.28, -0.22, side*0.18, side*-0.24)
		bs.bronze.AddEllipsoid([3]float64{side * 0.20, headBase[1] + 0.15, headBase[2] + 0.22}, 0.048, 0.045, 0.055, 6, 10)
		// Swept horns / carved ear fins flaring backward
		hornStart := [3]float64{side * 0.16, headBase[1] + 0.22, headBase[2] + 0.04}
		hornMid := [3]float64{side * 0.34, headBase[1] + 0.42, headBase[2] - 0.24}
		hornTip := [3]float64{side * 0.44, headBase[1] + 0.56, headBase[2] - 0.50}
		bs.tarredOak.AddTubeBetween(hornStart, hornMid, 0.065, 0.045, 8, true)
		bs.bronze.AddTubeBetween(hornMid, hornTip, 0.045, 0.014, 8, true)
		// Carved beard scroll tufts under jaw
		bs.carvedWood.AddBeamBetween(
			[3]float64{side * 0.12, headBase[1] - 0.14, headBase[2] + 0.20},
			[3]float64{side * 0.18, headBase[1] - 0.34, headBase[2] + 0.04},
			0.06, 0.06,
		)
	}
}

// -----------------------------------------------------------------------------
// Prop 2: mead-table — Viking banquet table, flanking benches, horns & tankards
// -----------------------------------------------------------------------------

func vkngBuildMeadTable(bs *vkngBuilderSet, w, d, h float64, rng *vkngRNG) {
	tableW := w
	tableD := d * 0.44
	tableH := h * 0.74
	topThick := 0.085

	// Heavy oak plank tabletop (4 planks with bevelled gaps).
	planks := 4
	plankD := (tableD - 0.045) / float64(planks)
	for i := range planks {
		z0 := -tableD*0.5 + float64(i)*(plankD+0.015)
		bs.carvedWood.AddBox(-tableW*0.5, tableH-topThick, z0, tableW*0.5, tableH, z0+plankD)
	}
	// End breadboard cleats & iron strap bindings with rivets.
	for _, sx := range []float64{-1, 1} {
		ex := sx * (tableW*0.5 - 0.07)
		bs.tarredOak.AddBox(ex-0.07, tableH-topThick-0.02, -tableD*0.5-0.01, ex+0.07, tableH+0.005, tableD*0.5+0.01)
		bs.iron.AddBox(ex-0.04, tableH-topThick-0.025, -tableD*0.5-0.02, ex+0.04, tableH+0.012, tableD*0.5+0.02)
		for _, rz := range []float64{-tableD * 0.36, 0, tableD * 0.36} {
			bs.bronze.AddEllipsoid([3]float64{ex, tableH + 0.015, rz}, 0.022, 0.014, 0.022, 4, 8)
		}
	}

	// Twin heavy trestle legs with splayed feet and wedged stretcher beam.
	trestleX := tableW * 0.34
	for _, sx := range []float64{-1, 1} {
		tx := sx * trestleX
		// Floor runner foot
		bs.tarredOak.AddFrustumBox(tx-0.11, 0, -tableD*0.48, tx+0.11, 0.11, tableD*0.48, 0.88, 0.90)
		// Twin X-braced trestle uprights
		bs.tarredOak.AddBeamBetween([3]float64{tx, 0.08, -tableD * 0.34}, [3]float64{tx, tableH - topThick, tableD * 0.28}, 0.11, 0.11)
		bs.tarredOak.AddBeamBetween([3]float64{tx, 0.08, tableD * 0.34}, [3]float64{tx, tableH - topThick, -tableD * 0.28}, 0.11, 0.11)
		// Upper support bolster
		bs.tarredOak.AddBox(tx-0.09, tableH-topThick-0.10, -tableD*0.44, tx+0.09, tableH-topThick, tableD*0.44)
	}
	// Longitudinal wedged stretcher beam + mortise pegs.
	bs.tarredOak.AddBox(-trestleX-0.22, 0.24, -0.06, trestleX+0.22, 0.36, 0.06)
	for _, sx := range []float64{-1, 1} {
		bs.iron.AddBox(sx*(trestleX+0.14), 0.20, -0.075, sx*(trestleX+0.18), 0.40, 0.075)
	}

	// Flanking oak banquet benches on both sides (+Z and -Z).
	benchH := tableH * 0.58
	benchD := 0.34
	benchW := tableW * 0.90
	for _, sz := range []float64{-1, 1} {
		bz := sz * (tableD*0.5 + 0.38)
		bs.carvedWood.AddBox(-benchW*0.5, benchH-0.055, bz-benchD*0.5, benchW*0.5, benchH, bz+benchD*0.5)
		for _, sx := range []float64{-1, 1} {
			lx := sx * benchW * 0.38
			bs.tarredOak.AddBeamBetween([3]float64{lx, 0, bz - benchD*0.42}, [3]float64{lx, benchH - 0.05, bz - benchD*0.24}, 0.08, 0.08)
			bs.tarredOak.AddBeamBetween([3]float64{lx, 0, bz + benchD*0.42}, [3]float64{lx, benchH - 0.05, bz + benchD*0.24}, 0.08, 0.08)
			bs.tarredOak.AddBox(lx-0.05, 0.12, bz-benchD*0.36, lx+0.05, 0.19, bz+benchD*0.36)
		}
		bs.tarredOak.AddBox(-benchW*0.38, 0.13, bz-0.035, benchW*0.38, 0.18, bz+0.035)
	}

	// Tabletop feast props: wooden trenchers, iron-banded mead tankards, curved drinking horns, bronze pitcher.
	places := 4
	for i := range places {
		px := -tableW*0.36 + float64(i)*(tableW*0.72/float64(places-1)) + rng.RangeF(-0.04, 0.04)
		for _, sz := range []float64{-1, 1} {
			pz := sz * tableD * 0.28
			// Carved wooden trencher plate
			bs.carvedWood.AddCylinder(px, tableH, pz, 0.13, 0.145, 0.025, 12, true, true)
			// Iron-banded oak mead tankard
			mx := px + 0.18*sz
			mz := pz - 0.06*sz
			bs.carvedWood.AddCylinder(mx, tableH, mz, 0.055, 0.046, 0.14, 10, true, true)
			bs.iron.AddCylinder(mx, tableH+0.025, mz, 0.056, 0.054, 0.018, 10, false, false)
			bs.iron.AddCylinder(mx, tableH+0.10, mz, 0.050, 0.048, 0.018, 10, false, false)
			bs.iron.AddTorus([3]float64{mx + 0.055, tableH + 0.07, mz}, 0.035, 0.009, 10, 6, math.Pi/2, 0, 0)
		}
	}

	// Centerpiece bronze mead pitcher and two curved drinking horns on iron stands.
	bs.bronze.AddCylinder(0, tableH, 0, 0.09, 0.12, 0.14, 14, true, false)
	bs.bronze.AddCylinder(0, tableH+0.14, 0, 0.12, 0.065, 0.14, 14, false, true)
	bs.bronze.AddTorus([3]float64{0.11, tableH + 0.16, 0}, 0.06, 0.012, 12, 6, math.Pi/2, 0, 0)

	for _, hx := range []float64{-tableW * 0.18, tableW * 0.18} {
		// Iron cradle stand
		bs.iron.AddBox(hx-0.09, tableH, -0.05, hx+0.09, tableH+0.015, 0.05)
		bs.iron.AddBeamBetween([3]float64{hx - 0.06, tableH + 0.01, 0}, [3]float64{hx - 0.06, tableH + 0.09, 0}, 0.018, 0.018)
		bs.iron.AddBeamBetween([3]float64{hx + 0.06, tableH + 0.01, 0}, [3]float64{hx + 0.06, tableH + 0.09, 0}, 0.018, 0.018)
		// Curved drinking horn (4-segment tapered curve)
		p0 := [3]float64{hx - 0.11, tableH + 0.11, 0}
		p1 := [3]float64{hx - 0.02, tableH + 0.09, 0.02}
		p2 := [3]float64{hx + 0.08, tableH + 0.12, 0.03}
		p3 := [3]float64{hx + 0.15, tableH + 0.19, 0.01}
		bs.ochre.AddTubeBetween(p0, p1, 0.042, 0.033, 10, true)
		bs.ochre.AddTubeBetween(p1, p2, 0.033, 0.021, 10, true)
		bs.bronze.AddTubeBetween(p2, p3, 0.021, 0.008, 8, true)
		bs.bronze.AddTorus(p0, 0.043, 0.007, 10, 6, 0, math.Pi/2, 0)
	}
}

// -----------------------------------------------------------------------------
// Prop 3: runestone — Carved Norse memorial granite monolith with painted runes
// -----------------------------------------------------------------------------

func vkngBuildRunestone(bs *vkngBuilderSet, w, d, h float64, rng *vkngRNG) {
	// Rough-hewn cairn plinth base with surrounding granite boulders.
	bs.granite.AddFrustumBox(-w*0.48, 0, -d*0.46, w*0.48, 0.28, d*0.46, 0.86, 0.84)
	bs.granite.AddFrustumBox(-w*0.38, 0.28, -d*0.36, w*0.38, 0.46, d*0.36, 0.88, 0.88)

	boulderCount := 7
	for i := range boulderCount {
		ang := 2.0*math.Pi*float64(i)/float64(boulderCount) + rng.RangeF(-0.18, 0.18)
		dist := w*0.36 + rng.RangeF(0.0, 0.12)
		rx := rng.RangeF(0.14, 0.22)
		ry := rng.RangeF(0.10, 0.18)
		rz := rng.RangeF(0.13, 0.21)
		bs.granite.AddEllipsoid([3]float64{math.Cos(ang) * dist, ry * 0.72, math.Sin(ang) * dist * 0.78}, rx, ry, rz, 6, 9)
	}

	// Standing tapered granite monolith (3 stacked bevelled tiers + arched crown).
	leanX := rng.RangeF(-0.04, 0.04)
	baseW := w * 0.56
	baseD := d * 0.34
	tier1Y := 0.44
	tier2Y := h * 0.42
	tier3Y := h * 0.78
	crownY := h * 0.94

	bs.granite.AddFrustumBox(-baseW*0.5, tier1Y, -baseD*0.5, baseW*0.5, tier2Y, baseD*0.5, 0.94, 0.92)
	bs.granite.AddFrustumBox(-baseW*0.47+leanX*0.5, tier2Y, -baseD*0.46, baseW*0.47+leanX*0.5, tier3Y, baseD*0.46, 0.84, 0.86)
	bs.granite.AddFrustumBox(-baseW*0.39+leanX, tier3Y, -baseD*0.39, baseW*0.39+leanX, crownY, baseD*0.39, 0.52, 0.66)
	bs.granite.AddEllipsoid([3]float64{leanX, crownY - 0.02, 0}, baseW*0.21, h*0.08, baseD*0.25, 6, 10)

	// Carved raised serpent border arch & painted crimson Futhark rune glyphs on front (+Z) and back (-Z).
	for _, sz := range []float64{-1, 1} {
		faceZ := sz * (baseD*0.46 + 0.015)
		// Outer crimson-ochre serpent border frame
		bs.crimson.AddBox(-baseW*0.34, tier1Y+0.18, faceZ-0.012, -baseW*0.28, tier3Y-0.06, faceZ+0.012)
		bs.crimson.AddBox(baseW*0.28, tier1Y+0.18, faceZ-0.012, baseW*0.34, tier3Y-0.06, faceZ+0.012)
		bs.crimson.AddBox(-baseW*0.34, tier1Y+0.18, faceZ-0.012, baseW*0.34, tier1Y+0.25, faceZ+0.012)
		// Top arched serpent knotwork bars
		bs.crimson.AddBeamBetween([3]float64{-baseW * 0.30, tier3Y - 0.06, faceZ}, [3]float64{leanX, crownY - 0.10, faceZ * 0.88}, 0.06, 0.025)
		bs.crimson.AddBeamBetween([3]float64{baseW * 0.30, tier3Y - 0.06, faceZ}, [3]float64{leanX, crownY - 0.10, faceZ * 0.88}, 0.06, 0.025)

		// Central geometric Nordic cross / sun-wheel knot
		cx := leanX * 0.5
		cy := h * 0.62
		bs.ochre.AddTorus([3]float64{cx, cy, faceZ * 0.96}, 0.17, 0.022, 16, 6, math.Pi/2, 0, 0)
		bs.crimson.AddBox(cx-0.025, cy-0.24, faceZ-0.015, cx+0.025, cy+0.24, faceZ+0.015)
		bs.crimson.AddBox(cx-0.22, cy-0.025, faceZ-0.015, cx+0.22, cy+0.025, faceZ+0.015)

		// Vertical rune inscription strokes along left & right bands
		for row := range 5 {
			ry := tier1Y + 0.36 + float64(row)*0.26
			for _, side := range []float64{-1, 1} {
				rx := side * baseW * 0.18
				bs.crimson.AddBox(rx-0.014, ry, faceZ-0.012, rx+0.014, ry+0.16, faceZ+0.012)
				bs.crimson.AddBeamBetween(
					[3]float64{rx, ry + 0.06, faceZ},
					[3]float64{rx + side*0.075, ry + 0.14, faceZ},
					0.022, 0.018,
				)
				if row%2 == 0 {
					bs.crimson.AddBeamBetween(
						[3]float64{rx, ry + 0.11, faceZ},
						[3]float64{rx - side*0.06, ry + 0.03, faceZ},
						0.020, 0.018,
					)
				}
			}
		}
	}

	// Bronze offering bowl and iron ring mount at front plinth step.
	bs.bronze.AddCylinder(0, 0.46, d*0.30, 0.09, 0.15, 0.10, 12, true, true)
	bs.embers.AddEllipsoid([3]float64{0, 0.55, d * 0.30}, 0.10, 0.03, 0.10, 5, 10)
}

// -----------------------------------------------------------------------------
// Prop 4: shield-rack — Timber armory rack with painted Norse round shields & axes
// -----------------------------------------------------------------------------

func vkngBuildShieldRack(bs *vkngBuilderSet, w, d, h float64, rng *vkngRNG) {
	// Heavy tarred oak A-frame trestle stand.
	endX := w * 0.44
	for _, sx := range []float64{-1, 1} {
		px := sx * endX
		// Splayed floor skid
		bs.tarredOak.AddBox(px-0.07, 0, -d*0.46, px+0.07, 0.10, d*0.46)
		// Angled front & rear A-frame legs
		bs.tarredOak.AddBeamBetween([3]float64{px, 0.08, -d * 0.38}, [3]float64{px, h * 0.88, -0.05}, 0.10, 0.10)
		bs.tarredOak.AddBeamBetween([3]float64{px, 0.08, d * 0.38}, [3]float64{px, h * 0.88, 0.05}, 0.10, 0.10)
		// Iron corner bracket & apex finial cap
		bs.iron.AddBox(px-0.08, h*0.84, -0.09, px+0.08, h*0.92, 0.09)
		bs.bronze.AddCylinder(px, h*0.92, 0, 0.055, 0.015, 0.10, 8, true, true)
	}
	// Longitudinal shield support rails (lower cradle + upper leaning beam).
	bs.tarredOak.AddBox(-endX-0.08, 0.30, d*0.18, endX+0.08, 0.39, d*0.28)
	bs.tarredOak.AddBox(-endX-0.08, 0.30, -d*0.28, endX+0.08, 0.39, -d*0.18)
	bs.tarredOak.AddBox(-endX-0.08, h*0.76, -0.06, endX+0.08, h*0.85, 0.06)

	// 4 overlapping painted Viking round shields resting on the rack.
	shieldCount := 4
	shieldR := min(w*0.175, h*0.28)
	for i := range shieldCount {
		t := float64(i) / float64(shieldCount-1)
		sx := -w*0.33 + t*(w*0.66)
		sy := 0.38 + shieldR*0.96
		sz := 0.14 + float64(i%2)*0.045
		tiltX := -0.18 + rng.RangeF(-0.04, 0.04)
		yawY := rng.RangeF(-0.08, 0.08)

		vkngAddRoundShield(bs, [3]float64{sx, sy, sz}, shieldR, tiltX, yawY, i%2 == 0)
	}

	// Two iron-headed bearded Viking battle axes leaning in side notches.
	for _, side := range []float64{-1, 1} {
		axX := side * (endX + 0.12)
		shaftBot := [3]float64{axX + side*0.04, 0.02, -d * 0.24}
		shaftTop := [3]float64{axX - side*0.04, h * 0.94, 0.06}
		bs.carvedWood.AddTubeBetween(shaftBot, shaftTop, 0.024, 0.022, 8, true)
		bs.bronze.AddCylinder(shaftTop[0], shaftTop[1]-0.04, shaftTop[2], 0.028, 0.028, 0.04, 8, true, true)
		// Bearded iron axe blade
		bladeCenter := [3]float64{shaftTop[0] + side*0.11, shaftTop[1] - 0.12, shaftTop[2]}
		bs.iron.AddRotatedBox(bladeCenter, 0.20, 0.24, 0.026, 0, 0, side*-0.12)
		bs.iron.AddRotatedBox([3]float64{shaftTop[0] - side*0.05, shaftTop[1] - 0.08, shaftTop[2]}, 0.07, 0.07, 0.045, 0, 0, 0)
	}
}

func vkngAddRoundShield(bs *vkngBuilderSet, center [3]float64, radius, rx, ry float64, primaryCrimson bool) {
	// Build a 16-segment painted round shield in local XY plane (+Z facing), then transform.
	segs := 16
	thick := 0.036
	xf := func(lp [3]float64) [3]float64 {
		return vkngVecAdd(center, vkngRotEuler(lp, rx, ry, 0))
	}

	for i := range segs {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		// Alternate crimson & ochre painted quarters on the shield face.
		quadrant := (i / (segs / 4)) % 2
		useCrimson := (quadrant == 0) == primaryCrimson
		faceB := &bs.ochre
		if useCrimson {
			faceB = &bs.crimson
		}

		fCenter := xf([3]float64{0, 0, thick * 0.5})
		f0 := xf([3]float64{radius * c0, radius * s0, thick * 0.5})
		f1 := xf([3]float64{radius * c1, radius * s1, thick * 0.5})
		faceB.AddTri(fCenter, f0, f1, 1.0)

		// Wooden planked back face
		bCenter := xf([3]float64{0, 0, -thick * 0.5})
		b0 := xf([3]float64{radius * c0, radius * s0, -thick * 0.5})
		b1 := xf([3]float64{radius * c1, radius * s1, -thick * 0.5})
		bs.carvedWood.AddTri(bCenter, b1, b0, 1.0)

		// Outer iron rim band
		bs.iron.AddQuad(b0, f0, f1, b1, 1.0)
	}

	// Raised iron rim torus & central hammered iron boss (umbo) + rivet ring.
	bs.iron.AddTorus(center, radius, 0.022, 16, 6, math.Pi/2+rx, ry, 0)
	bossPos := xf([3]float64{0, 0, thick * 0.5})
	bs.iron.AddEllipsoid(bossPos, radius*0.24, radius*0.24, radius*0.18, 6, 12)
	for i := range 6 {
		ang := 2.0 * math.Pi * float64(i) / 6.0
		rv := xf([3]float64{math.Cos(ang) * radius * 0.28, math.Sin(ang) * radius * 0.28, thick * 0.58})
		bs.bronze.AddEllipsoid(rv, 0.015, 0.015, 0.015, 4, 6)
	}
	// Rear wooden grip bar
	bs.tarredOak.AddBeamBetween(xf([3]float64{-radius * 0.45, 0, -thick * 0.75}), xf([3]float64{radius * 0.45, 0, -thick * 0.75}), 0.04, 0.04)
}

// -----------------------------------------------------------------------------
// Prop 5: hearth-pit — Longhouse stone fire hearth, logs, glowing embers & cauldron
// -----------------------------------------------------------------------------

func vkngBuildHearthPit(bs *vkngBuilderSet, w, d, h float64, rng *vkngRNG) {
	// Dry-stone granite curbing ring (oval/octagonal stone blocks).
	stoneCount := 14
	curbH := 0.34
	rx := w * 0.44
	rz := d * 0.44
	for i := range stoneCount {
		ang := 2.0 * math.Pi * float64(i) / float64(stoneCount)
		sx := math.Cos(ang) * rx
		sz := math.Sin(ang) * rz
		bh := curbH + rng.RangeF(-0.03, 0.04)
		bw := 0.42 + rng.RangeF(-0.03, 0.03)
		bd := 0.30 + rng.RangeF(-0.02, 0.03)
		bs.granite.AddRotatedBox([3]float64{sx, bh * 0.5, sz}, bw, bh, bd, 0, -ang+math.Pi/2, 0)
	}
	// Recessed ash & ember hearth floor.
	bs.granite.AddCylinder(0, 0, 0, rx*0.92, rx*0.92, 0.12, 16, true, true)
	bs.embers.AddEllipsoid([3]float64{0, 0.15, 0}, rx*0.58, 0.12, rz*0.56, 6, 14)

	// Scattered glowing ember coals.
	for i := range 9 {
		ang := 2.0*math.Pi*float64(i)/9.0 + rng.RangeF(-0.2, 0.2)
		dist := rng.RangeF(0.14, rx*0.48)
		bs.embers.AddEllipsoid([3]float64{math.Cos(ang) * dist, 0.17, math.Sin(ang) * dist * (rz / rx)}, 0.08, 0.05, 0.07, 4, 7)
	}

	// Split oak firewood logs stacked over the glowing embers.
	logCount := 6
	for i := range logCount {
		ang := 2.0*math.Pi*float64(i)/float64(logCount) + rng.RangeF(-0.12, 0.12)
		p0 := [3]float64{math.Cos(ang) * rx * 0.62, 0.16, math.Sin(ang) * rz * 0.62}
		p1 := [3]float64{-math.Cos(ang) * 0.12, 0.46 + rng.RangeF(-0.04, 0.05), -math.Sin(ang) * 0.12}
		bs.tarredOak.AddTubeBetween(p0, p1, 0.065, 0.055, 8, true)
	}

	// Twin forged iron A-frame cauldron stanchions straddling the hearth + crossbar.
	spanX := rx + 0.12
	barY := h * 0.90
	for _, sx := range []float64{-1, 1} {
		fx := sx * spanX
		bs.iron.AddTubeBetween([3]float64{fx, 0, -rz * 0.42}, [3]float64{fx, barY, 0}, 0.036, 0.028, 8, true)
		bs.iron.AddTubeBetween([3]float64{fx, 0, rz * 0.42}, [3]float64{fx, barY, 0}, 0.036, 0.028, 8, true)
		// Decorative forged scroll curl at apex
		bs.iron.AddTorus([3]float64{fx, barY + 0.07, 0}, 0.06, 0.016, 10, 6, 0, math.Pi/2, 0)
	}
	bs.iron.AddTubeBetween([3]float64{-spanX - 0.14, barY, 0}, [3]float64{spanX + 0.14, barY, 0}, 0.032, 0.032, 10, true)

	// Hanging iron chain links & riveted cast-iron stew cauldron.
	cauldronTopY := barY - 0.48
	chainLinks := 5
	for i := range chainLinks {
		ly := barY - 0.06 - float64(i)*0.085
		yaw := 0.0
		if i%2 == 1 {
			yaw = math.Pi / 2
		}
		bs.iron.AddTorus([3]float64{0, ly, 0}, 0.042, 0.011, 10, 6, math.Pi/2, yaw, 0)
	}
	// Cauldron bail handle & belly
	cauldronR := min(rx*0.42, 0.44)
	bs.iron.AddTorus([3]float64{0, cauldronTopY + 0.04, 0}, cauldronR*0.92, 0.018, 16, 6, 0, 0, 0)
	bs.iron.AddEllipsoid([3]float64{0, cauldronTopY - cauldronR*0.52, 0}, cauldronR, cauldronR*0.78, cauldronR, 8, 16)
	bs.bronze.AddTorus([3]float64{0, cauldronTopY - cauldronR*0.26, 0}, cauldronR*0.99, 0.018, 16, 6, 0, 0, 0)
}

// -----------------------------------------------------------------------------
// Prop 6: timber-gate — Fortified Norse palisade & longhouse gateway arch
// -----------------------------------------------------------------------------

func vkngBuildTimberGate(bs *vkngBuilderSet, w, d, h float64, rng *vkngRNG) {
	clearW := w * 0.48
	postX := clearW*0.5 + 0.24
	lintelY := h * 0.68

	// Twin granite post footings & massive vertical tarred oak gateposts.
	for _, sx := range []float64{-1, 1} {
		px := sx * postX
		bs.granite.AddFrustumBox(px-0.30, 0, -0.34, px+0.30, 0.34, 0.34, 0.88, 0.88)
		bs.tarredOak.AddBox(px-0.20, 0.34, -0.22, px+0.20, lintelY+0.28, 0.22)
		// Carved bronze collar bands on posts
		bs.iron.AddBox(px-0.22, 0.44, -0.24, px+0.22, 0.54, 0.24)
		bs.iron.AddBox(px-0.22, lintelY-0.16, -0.24, px+0.22, lintelY-0.06, 0.24)
		// Diagonal knee braces supporting the lintel
		bs.tarredOak.AddBeamBetween([3]float64{px - sx*0.18, lintelY - 0.68, 0}, [3]float64{px - sx*0.72, lintelY - 0.04, 0}, 0.14, 0.14)
	}

	// Heavy carved lintel beam & double-pitched Norse shingle gable roof.
	bs.tarredOak.AddBox(-postX-0.46, lintelY-0.04, -0.26, postX+0.46, lintelY+0.30, 0.26)
	bs.carvedWood.AddBox(-postX-0.36, lintelY+0.04, 0.25, postX+0.36, lintelY+0.22, 0.29)
	// Decorative crimson/ochre rune shield medallion centered on lintel.
	vkngAddRoundShield(bs, [3]float64{0, lintelY + 0.13, 0.31}, 0.30, 0, 0, true)

	// Pitched gable rafters & roof slopes + crossed dragon-tail ridge finials.
	ridgeY := h * 0.90
	eaveX := postX + 0.68
	roofD := d * 0.92
	for _, sx := range []float64{-1, 1} {
		// Sloped roof deck
		midX := sx * eaveX * 0.5
		midY := 0.5 * (lintelY + 0.26 + ridgeY)
		slopeLen := math.Hypot(eaveX, ridgeY-(lintelY+0.26))
		slopeAng := math.Atan2(ridgeY-(lintelY+0.26), eaveX)
		bs.tarredOak.AddRotatedBox([3]float64{midX, midY, 0}, slopeLen, 0.14, roofD, 0, 0, -sx*slopeAng)
		// Crossed bargeboards extending past the ridge as Norse dragon horns
		bs.carvedWood.AddBeamBetween(
			[3]float64{sx * eaveX, lintelY + 0.24, roofD * 0.46},
			[3]float64{-sx * 0.36, h, roofD * 0.46},
			0.12, 0.16,
		)
		bs.carvedWood.AddBeamBetween(
			[3]float64{sx * eaveX, lintelY + 0.24, -roofD * 0.46},
			[3]float64{-sx * 0.36, h, -roofD * 0.46},
			0.12, 0.16,
		)
		bs.bronze.AddEllipsoid([3]float64{-sx * 0.36, h, roofD * 0.46}, 0.06, 0.06, 0.06, 5, 8)
	}
	bs.tarredOak.AddBox(-0.10, ridgeY-0.06, -roofD*0.50, 0.10, ridgeY+0.12, roofD*0.50)

	// Double-leaf planked oak gate doors with iron strap hinges & ring knockers.
	leafW := clearW*0.5 - 0.03
	doorH := lintelY - 0.10
	ajarAngle := rng.RangeF(0.06, 0.28)
	for _, sx := range []float64{-1, 1} {
		hingeX := sx * (clearW * 0.5)
		yaw := sx * ajarAngle
		leafCenter := [3]float64{
			hingeX - sx*(leafW*0.5)*math.Cos(yaw),
			doorH * 0.5,
			-(leafW * 0.5) * math.Sin(math.Abs(yaw)),
		}
		bs.carvedWood.AddRotatedBox(leafCenter, leafW, doorH, 0.12, 0, yaw, 0)
		// 3 horizontal iron strap hinges per door leaf
		for _, hy := range []float64{doorH * 0.20, doorH * 0.52, doorH * 0.82} {
			bs.iron.AddRotatedBox([3]float64{leafCenter[0], hy, leafCenter[2]}, leafW*0.92, 0.09, 0.15, 0, yaw, 0)
		}
		// Forged bronze/iron ring knocker
		knockX := hingeX - sx*(leafW*0.78)*math.Cos(yaw)
		knockZ := -(leafW*0.78)*math.Sin(math.Abs(yaw)) + 0.10
		bs.bronze.AddTorus([3]float64{knockX, doorH * 0.46, knockZ}, 0.09, 0.018, 12, 6, math.Pi/2, yaw, 0)
	}

	// Flanking pointed palisade log stakes outside both gateposts.
	stakesPerSide := 4
	for _, sx := range []float64{-1, 1} {
		for i := range stakesPerSide {
			stX := sx * (postX + 0.36 + float64(i)*0.24)
			stH := lintelY*0.82 + rng.RangeF(-0.18, 0.20)
			bs.tarredOak.AddCylinder(stX, 0, 0, 0.105, 0.095, stH-0.28, 8, true, false)
			bs.tarredOak.AddCylinder(stX, stH-0.28, 0, 0.095, 0.008, 0.28, 8, false, true)
		}
		// Horizontal palisade lash beam
		bs.tarredOak.AddBox(sx*(postX+0.22), lintelY*0.42, -0.14, sx*(postX+1.20), lintelY*0.50, 0.14)
	}
}

// -----------------------------------------------------------------------------
// Prop 7: war-banner — Tall Norse clan battle standard with woven wool cloth
// -----------------------------------------------------------------------------

func vkngBuildWarBanner(bs *vkngBuilderSet, w, d, h float64, rng *vkngRNG) {
	// Weighted octagonal granite socket base with iron collar clamps.
	bs.granite.AddCylinder(0, 0, 0, 0.34, 0.26, 0.28, 8, true, true)
	bs.iron.AddCylinder(0, 0.28, 0, 0.11, 0.08, 0.18, 10, true, true)

	// Tall ash/oak standard shaft with bronze grip bands.
	poleTopY := h * 0.90
	bs.tarredOak.AddCylinder(0, 0.28, 0, 0.048, 0.036, poleTopY-0.28, 10, true, true)
	for _, gy := range []float64{1.1, 1.5, 2.4, poleTopY - 0.18} {
		bs.bronze.AddCylinder(0, gy, 0, 0.048, 0.048, 0.06, 10, true, true)
	}

	// Forged iron spearhead & raven-wing crest finial at apex.
	bs.iron.AddCylinder(0, poleTopY, 0, 0.042, 0.006, h-poleTopY, 6, true, true)
	bs.bronze.AddTorus([3]float64{0, poleTopY + 0.02, 0}, 0.06, 0.015, 12, 6, 0, 0, 0)
	for _, sx := range []float64{-1, 1} {
		bs.iron.AddBeamBetween(
			[3]float64{sx * 0.04, poleTopY + 0.06, 0},
			[3]float64{sx * 0.20, poleTopY + 0.22, 0},
			0.028, 0.045,
		)
	}

	// Horizontal crossbar with bronze dragon-end finials.
	barY := poleTopY - 0.18
	barHalfW := w * 0.46
	bs.tarredOak.AddTubeBetween([3]float64{-barHalfW, barY, 0}, [3]float64{barHalfW, barY, 0}, 0.028, 0.028, 8, true)
	for _, sx := range []float64{-1, 1} {
		bs.bronze.AddEllipsoid([3]float64{sx * (barHalfW + 0.05), barY, 0}, 0.065, 0.045, 0.045, 6, 10)
		bs.bronze.AddCylinder(sx*barHalfW*0.86, barY-0.16, 0, 0.018, 0.008, 0.16, 6, true, true)
	}

	// Woven wool hanging war banner with gentle wind wave & swallowtail notch.
	clothW := barHalfW * 1.68
	clothH := h * 0.56
	cols := 10
	rows := 14
	wavePhase := rng.RangeF(0, math.Pi*2.0)
	waveAmp := 0.08 + rng.RangeF(0, 0.05)

	grid := make([][][3]float64, rows+1)
	for r := 0; r <= rows; r++ {
		v := float64(r) / float64(rows) // 0 at top bar, 1 at bottom hem
		grid[r] = make([][3]float64, cols+1)
		for c := 0; c <= cols; c++ {
			u := float64(c)/float64(cols) - 0.5 // -0.5..0.5
			x := u * clothW
			// Swallowtail V-notch along the bottom hem
			notchLift := 0.0
			if v > 0.72 {
				centerFactor := max(0.0, 1.0-math.Abs(u)*2.2)
				notchLift = ((v - 0.72) / 0.28) * centerFactor * clothH * 0.24
			}
			y := barY - 0.04 - v*clothH + notchLift
			z := 0.055 + math.Sin(v*math.Pi*2.2+u*2.4+wavePhase)*waveAmp*v
			grid[r][c] = [3]float64{x, y, z}
		}
	}

	for r := range rows {
		for c := range cols {
			p00 := grid[r][c]
			p10 := grid[r][c+1]
			p11 := grid[r+1][c+1]
			p01 := grid[r+1][c]
			// Ochre woven border stripes along left, right, and top edges.
			if c == 0 || c == cols-1 || r == 0 {
				bs.ochre.AddQuad(p00, p01, p11, p10, 1.0)
				bs.ochre.AddQuad(p00, p10, p11, p01, 1.0) // back of the cloth; the paint of the shields is single-sided
			} else {
				bs.wool.AddQuad(p00, p01, p11, p10, 1.0)
			}
		}
	}

	// Bronze hanging rings attaching the cloth to the crossbar.
	for i := range 5 {
		rx := -clothW*0.42 + float64(i)*(clothW*0.84/4.0)
		bs.bronze.AddTorus([3]float64{rx, barY - 0.01, 0.025}, 0.032, 0.008, 10, 6, 0, math.Pi/2, 0)
	}
}

// -----------------------------------------------------------------------------
// Prop 8: longhouse-hall — Assembled Norse mead hall vignette combining props
// -----------------------------------------------------------------------------

func vkngBuildLonghouseHall(bs *vkngBuilderSet, w, d, h float64, rng *vkngRNG) {
	hw := w * 0.5
	hd := d * 0.5
	deckH := 0.26

	// Stone foundation curb and heavy timber planked hall floor.
	bs.granite.AddFrustumBox(-hw, 0, -hd, hw, deckH*0.75, hd, 0.99, 0.99)
	bs.tarredOak.AddBox(-hw*0.97, deckH*0.75, -hd*0.97, hw*0.97, deckH, hd*0.97)
	// Raised high-seat dais at rear (-Z) of the mead hall.
	daisH := 0.32
	bs.carvedWood.AddBox(-hw*0.52, deckH, -hd*0.92, hw*0.52, deckH+daisH, -hd*0.64)
	bs.tarredOak.AddBox(-hw*0.44, deckH, -hd*0.64, hw*0.44, deckH+daisH*0.5, -hd*0.56)

	// Carved Jarl high-seat throne on the rear dais.
	throneZ := -hd * 0.78
	bs.tarredOak.AddBox(-0.68, deckH+daisH, throneZ-0.44, 0.68, deckH+daisH+0.56, throneZ+0.36)
	bs.carvedWood.AddBox(-0.62, deckH+daisH+0.56, throneZ-0.42, 0.62, deckH+daisH+1.78, throneZ-0.28)
	for _, sx := range []float64{-1, 1} {
		bs.tarredOak.AddBox(sx*0.60-0.10, deckH+daisH, throneZ-0.44, sx*0.60+0.10, deckH+daisH+2.10, throneZ-0.24)
		bs.bronze.AddEllipsoid([3]float64{sx * 0.60, deckH + daisH + 2.16, throneZ - 0.34}, 0.09, 0.11, 0.09, 6, 10)
		bs.tarredOak.AddBox(sx*0.56-0.08, deckH+daisH+0.56, throneZ-0.36, sx*0.56+0.08, deckH+daisH+0.96, throneZ+0.36)
	}

	// Row of massive carved stave pillars & overhead cross-tie roof beams along both aisles.
	bayCount := 4
	pillarX := hw * 0.68
	eaveY := h * 0.68
	for i := range bayCount {
		pz := -hd*0.62 + float64(i)*(hd*0.40)
		for _, sx := range []float64{-1, 1} {
			px := sx * pillarX
			bs.granite.AddCylinder(px, deckH, pz, 0.30, 0.24, 0.26, 8, true, true)
			bs.tarredOak.AddCylinder(px, deckH+0.26, pz, 0.20, 0.17, eaveY-deckH-0.26, 10, true, true)
			bs.iron.AddCylinder(px, deckH+0.50, pz, 0.21, 0.21, 0.10, 10, false, false)
			bs.bronze.AddCylinder(px, eaveY-0.34, pz, 0.185, 0.185, 0.10, 10, false, false)
			// Knee braces into overhead tie beam
			bs.tarredOak.AddBeamBetween([3]float64{px, eaveY - 0.85, pz}, [3]float64{px - sx*0.95, eaveY, pz}, 0.14, 0.14)
		}
		// Overhead A-frame tie beam & pitched rafters (open skeleton so interior props stay visible).
		bs.tarredOak.AddBox(-pillarX-0.30, eaveY-0.12, pz-0.14, pillarX+0.30, eaveY+0.14, pz+0.14)
		bs.tarredOak.AddBeamBetween([3]float64{-pillarX - 0.30, eaveY + 0.08, pz}, [3]float64{0, h, pz}, 0.16, 0.18)
		bs.tarredOak.AddBeamBetween([3]float64{pillarX + 0.30, eaveY + 0.08, pz}, [3]float64{0, h, pz}, 0.16, 0.18)
	}
	// Longitudinal ridge beam connecting all roof trusses.
	bs.tarredOak.AddBox(-0.14, h-0.16, -hd*0.72, 0.14, h+0.14, hd*0.72)

	// 1. Central hearth pit in the heart of the mead hall.
	var hearth vkngBuilderSet
	vkngBuildHearthPit(&hearth, 2.8, 2.2, 1.9, rng)
	vkngAppendSet(bs, &hearth, [3]float64{0, deckH, 0.0}, 0, 0, 0, 1.0)

	// 2. Twin mead banquet tables flanking the central hearth aisle.
	for _, sx := range []float64{-1, 1} {
		var table vkngBuilderSet
		vkngBuildMeadTable(&table, 3.6, 2.4, 1.05, rng)
		vkngAppendSet(bs, &table, [3]float64{sx * hw * 0.44, deckH, -0.35}, 0, math.Pi/2, 0, 0.92)
	}

	// 3. Shield racks stationed near the side aisles.
	for _, sx := range []float64{-1, 1} {
		var rack vkngBuilderSet
		vkngBuildShieldRack(&rack, 2.6, 1.1, 1.85, rng)
		vkngAppendSet(bs, &rack, [3]float64{sx * hw * 0.72, deckH, hd * 0.30}, 0, -sx*math.Pi/2, 0, 0.90)
	}

	// 4. Twin clan war banners flanking the Jarl's high seat dais.
	for _, sx := range []float64{-1, 1} {
		var banner vkngBuilderSet
		vkngBuildWarBanner(&banner, 1.35, 0.75, 4.2, rng)
		vkngAppendSet(bs, &banner, [3]float64{sx * hw * 0.46, deckH + daisH, -hd * 0.78}, 0, 0, 0, 0.88)
	}

	// 5. Fortified timber gateway at the front (+Z) entrance.
	var gate vkngBuilderSet
	vkngBuildTimberGate(&gate, 5.2, 1.6, 4.4, rng)
	vkngAppendSet(bs, &gate, [3]float64{0, deckH, hd * 0.84}, 0, 0, 0, 0.96)

	// 6. Carved dragon prow mounted proudly beside the entrance gable.
	var prow vkngBuilderSet
	vkngBuildDragonProw(&prow, 1.4, 2.6, 3.4, rng)
	vkngAppendSet(bs, &prow, [3]float64{-hw * 0.62, deckH, hd * 0.74}, 0, 0.28, 0, 0.78)

	// 7. Carved memorial runestone standing at the opposite front corner.
	var runeStone vkngBuilderSet
	vkngBuildRunestone(&runeStone, 1.7, 1.2, 3.2, rng)
	vkngAppendSet(bs, &runeStone, [3]float64{hw * 0.64, deckH, hd * 0.74}, 0, -0.32, 0, 0.86)
}
