package authorcore

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/atomicfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// SkateparkKind identifies one of the procedural urban skatepark prop presets.
type SkateparkKind string

// Supported procedural urban skatepark & street-sport prop kinds.
const (
	SkateparkHalfPipe      SkateparkKind = "half-pipe"
	SkateparkQuarterRamp   SkateparkKind = "quarter-ramp"
	SkateparkGrindRail     SkateparkKind = "grind-rail"
	SkateparkFunboxLedge   SkateparkKind = "funbox-ledge"
	SkateparkBowlCorner    SkateparkKind = "bowl-corner"
	SkateparkGraffitiWall  SkateparkKind = "graffiti-wall"
	SkateparkBleacherBench SkateparkKind = "bleacher-bench"
	SkateparkPlaza         SkateparkKind = "skate-plaza"
)

// Default options for procedural skatepark prop generation.
const (
	DefaultSkateparkKind SkateparkKind = SkateparkHalfPipe
	DefaultSkateparkSeed int64         = 1
)

// SkateparkKinds returns all 8 supported skatepark prop kinds in canonical order.
func SkateparkKinds() []string {
	return []string{
		string(SkateparkHalfPipe),
		string(SkateparkQuarterRamp),
		string(SkateparkGrindRail),
		string(SkateparkFunboxLedge),
		string(SkateparkBowlCorner),
		string(SkateparkGraffitiWall),
		string(SkateparkBleacherBench),
		string(SkateparkPlaza),
	}
}

// SkateparkOptions configures BuildSkateparkKit and WriteSkateparkGLB.
// Zero values for Width, Depth, Height, or Seed use the preset defaults.
type SkateparkOptions struct {
	Kind   SkateparkKind `json:"kind,omitempty"`
	Width  float64       `json:"width,omitempty"`
	Depth  float64       `json:"depth,omitempty"`
	Height float64       `json:"height,omitempty"`
	Seed   int64         `json:"seed,omitempty"`
}

// SkateparkReport summarizes geometry, materials, and world bounds of a generated skatepark prop.
type SkateparkReport struct {
	Kind        SkateparkKind  `json:"kind"`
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

type sktpDims struct {
	w, d, h float64
}

func sktpDefaultDims(kind SkateparkKind) (sktpDims, bool) {
	switch kind {
	case SkateparkHalfPipe:
		return sktpDims{w: 4.8, d: 9.2, h: 2.2}, true
	case SkateparkQuarterRamp:
		return sktpDims{w: 3.6, d: 3.2, h: 1.65}, true
	case SkateparkGrindRail:
		return sktpDims{w: 0.75, d: 3.8, h: 0.48}, true
	case SkateparkFunboxLedge:
		return sktpDims{w: 4.4, d: 6.4, h: 1.05}, true
	case SkateparkBowlCorner:
		return sktpDims{w: 4.8, d: 4.8, h: 1.85}, true
	case SkateparkGraffitiWall:
		return sktpDims{w: 5.4, d: 1.35, h: 3.1}, true
	case SkateparkBleacherBench:
		return sktpDims{w: 4.2, d: 2.1, h: 1.45}, true
	case SkateparkPlaza:
		return sktpDims{w: 16.0, d: 14.0, h: 3.4}, true
	default:
		return sktpDims{}, false
	}
}

type sktpResolvedOpts struct {
	kind    SkateparkKind
	width   float64
	depth   float64
	height  float64
	defDims sktpDims
	seed    int64
}

func sktpIsPosFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

func sktpResolveOptions(opts SkateparkOptions) (sktpResolvedOpts, error) {
	raw := strings.ToLower(strings.TrimSpace(string(opts.Kind)))
	kind := SkateparkKind(raw)
	if kind == "" {
		kind = DefaultSkateparkKind
	}
	defs, ok := sktpDefaultDims(kind)
	if !ok {
		return sktpResolvedOpts{}, fmt.Errorf("skatepark: unsupported kind %q (want one of: %s)", opts.Kind, strings.Join(SkateparkKinds(), ", "))
	}

	w := opts.Width
	if w == 0 {
		w = defs.w
	} else if !sktpIsPosFinite(w) {
		return sktpResolvedOpts{}, fmt.Errorf("skatepark: width must be positive, got %v", opts.Width)
	}

	d := opts.Depth
	if d == 0 {
		d = defs.d
	} else if !sktpIsPosFinite(d) {
		return sktpResolvedOpts{}, fmt.Errorf("skatepark: depth must be positive, got %v", opts.Depth)
	}

	h := opts.Height
	if h == 0 {
		h = defs.h
	} else if !sktpIsPosFinite(h) {
		return sktpResolvedOpts{}, fmt.Errorf("skatepark: height must be positive, got %v", opts.Height)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultSkateparkSeed
	}

	return sktpResolvedOpts{
		kind:    kind,
		width:   w,
		depth:   d,
		height:  h,
		defDims: defs,
		seed:    seed,
	}, nil
}

// sktpRNG is a deterministic xorshift64* PRNG for skatepark procedural variation.
type sktpRNG struct {
	state uint64
}

func sktpNewRNG(seed int64) *sktpRNG {
	s := uint64(seed) ^ 0x534b41544550524b
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	r := &sktpRNG{state: s}
	r.NextU64()
	r.NextU64()
	return r
}

func (r *sktpRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *sktpRNG) Unit() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *sktpRNG) RangeF(lo, hi float64) float64 {
	return lo + r.Unit()*(hi-lo)
}

func (r *sktpRNG) intN(n int) int {
	if n <= 1 {
		return 0
	}
	return int(r.NextU64() % uint64(n))
}

// -----------------------------------------------------------------------------
// Geometry accumulator & vector helpers (all prefixed with sktp)
// -----------------------------------------------------------------------------

type sktpMeshBuilder struct {
	pos []math3d.Vec3
	nrm []math3d.Vec3
	uv  []math3d.Vec2
	idx []uint32
}

type sktpBuilderSet struct {
	concrete   sktpMeshBuilder
	birchPly   sktpMeshBuilder
	galvSteel  sktpMeshBuilder
	paintRail  sktpMeshBuilder
	artPrimary sktpMeshBuilder
	artAccent  sktpMeshBuilder
	aluminum   sktpMeshBuilder
	rubberTrim sktpMeshBuilder
}

func (bs *sktpBuilderSet) AllBuilders() []*sktpMeshBuilder {
	return []*sktpMeshBuilder{
		&bs.concrete,
		&bs.birchPly,
		&bs.galvSteel,
		&bs.paintRail,
		&bs.artPrimary,
		&bs.artAccent,
		&bs.aluminum,
		&bs.rubberTrim,
	}
}

func sktpClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func sktpVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func sktpVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func sktpVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func sktpVecDot(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func sktpVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func sktpVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func sktpVecNorm(a [3]float64) [3]float64 {
	l := sktpVecLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func sktpToVec3(v [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])}
}

func sktpRotEuler(p [3]float64, rx, ry, rz float64) [3]float64 {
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

func sktpPlanarUV(p, n [3]float64, scale float64) math3d.Vec2 {
	ax, ay, az := math.Abs(n[0]), math.Abs(n[1]), math.Abs(n[2])
	if ay >= ax && ay >= az {
		return math3d.Vec2{X: float32(p[0] * scale), Y: float32(p[2] * scale)}
	}
	if ax >= az {
		return math3d.Vec2{X: float32(p[2] * scale), Y: float32(p[1] * scale)}
	}
	return math3d.Vec2{X: float32(p[0] * scale), Y: float32(p[1] * scale)}
}

func (b *sktpMeshBuilder) AddTri(a, c, d [3]float64, uvScale float64) {
	ab := sktpVecSub(c, a)
	ac := sktpVecSub(d, a)
	cr := sktpVecCross(ab, ac)
	if sktpVecLen(cr) < 1e-12 {
		return
	}
	n := sktpVecNorm(cr)
	base := uint32(len(b.pos))
	nv := sktpToVec3(n)
	b.pos = append(b.pos, sktpToVec3(a), sktpToVec3(c), sktpToVec3(d))
	b.nrm = append(b.nrm, nv, nv, nv)
	b.uv = append(b.uv,
		sktpPlanarUV(a, n, uvScale),
		sktpPlanarUV(c, n, uvScale),
		sktpPlanarUV(d, n, uvScale),
	)
	b.idx = append(b.idx, base, base+1, base+2)
}

func (b *sktpMeshBuilder) AddQuad(a, c, d, e [3]float64, uvScale float64) {
	ab := sktpVecSub(c, a)
	ad := sktpVecSub(e, a)
	cr := sktpVecCross(ab, ad)
	if sktpVecLen(cr) < 1e-12 {
		cr = sktpVecCross(sktpVecSub(d, c), sktpVecSub(e, c))
		if sktpVecLen(cr) < 1e-12 {
			return
		}
	}
	n := sktpVecNorm(cr)
	base := uint32(len(b.pos))
	nv := sktpToVec3(n)
	b.pos = append(b.pos, sktpToVec3(a), sktpToVec3(c), sktpToVec3(d), sktpToVec3(e))
	b.nrm = append(b.nrm, nv, nv, nv, nv)
	b.uv = append(b.uv,
		sktpPlanarUV(a, n, uvScale),
		sktpPlanarUV(c, n, uvScale),
		sktpPlanarUV(d, n, uvScale),
		sktpPlanarUV(e, n, uvScale),
	)
	b.idx = append(b.idx, base, base+1, base+2, base, base+2, base+3)
}

func (b *sktpMeshBuilder) AddSmoothQuad(
	p0, p1, p2, p3 [3]float64,
	n0, n1, n2, n3 [3]float64,
	uv0, uv1, uv2, uv3 math3d.Vec2,
) {
	base := uint32(len(b.pos))
	b.pos = append(b.pos, sktpToVec3(p0), sktpToVec3(p1), sktpToVec3(p2), sktpToVec3(p3))
	b.nrm = append(b.nrm,
		sktpToVec3(sktpVecNorm(n0)),
		sktpToVec3(sktpVecNorm(n1)),
		sktpToVec3(sktpVecNorm(n2)),
		sktpToVec3(sktpVecNorm(n3)),
	)
	b.uv = append(b.uv, uv0, uv1, uv2, uv3)
	b.idx = append(b.idx, base, base+1, base+2, base, base+2, base+3)
}

func (b *sktpMeshBuilder) AddBox(x0, y0, z0, x1, y1, z1 float64) {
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

	b.AddQuad(p001, p101, p111, p011, 1.0) // +Z
	b.AddQuad(p100, p000, p010, p110, 1.0) // -Z
	b.AddQuad(p101, p100, p110, p111, 1.0) // +X
	b.AddQuad(p000, p001, p011, p010, 1.0) // -X
	b.AddQuad(p011, p111, p110, p010, 1.0) // +Y
	b.AddQuad(p000, p100, p101, p001, 1.0) // -Y
}

func (b *sktpMeshBuilder) AddOrientedBox(center, size [3]float64, rx, ry, rz float64) {
	hx, hy, hz := size[0]*0.5, size[1]*0.5, size[2]*0.5
	if hx < 1e-6 || hy < 1e-6 || hz < 1e-6 {
		return
	}
	pt := func(lx, ly, lz float64) [3]float64 {
		return sktpVecAdd(center, sktpRotEuler([3]float64{lx, ly, lz}, rx, ry, rz))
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

func (b *sktpMeshBuilder) AddBeamBetween(a, c [3]float64, w, h float64) {
	dir := sktpVecSub(c, a)
	length := sktpVecLen(dir)
	if length < 1e-6 || w <= 0 || h <= 0 {
		return
	}
	fwd := sktpVecScale(dir, 1.0/length)
	upRef := [3]float64{0, 1, 0}
	if math.Abs(sktpVecDot(fwd, upRef)) > 0.96 {
		upRef = [3]float64{1, 0, 0}
	}
	right := sktpVecNorm(sktpVecCross(upRef, fwd))
	up := sktpVecCross(fwd, right)

	hw, hh := w*0.5, h*0.5
	pt := func(origin [3]float64, r, u float64) [3]float64 {
		return sktpVecAdd(origin, sktpVecAdd(sktpVecScale(right, r), sktpVecScale(up, u)))
	}

	a00 := pt(a, -hw, -hh)
	a10 := pt(a, hw, -hh)
	a11 := pt(a, hw, hh)
	a01 := pt(a, -hw, hh)

	c00 := pt(c, -hw, -hh)
	c10 := pt(c, hw, -hh)
	c11 := pt(c, hw, hh)
	c01 := pt(c, -hw, hh)

	b.AddQuad(a00, a10, c10, c00, 1.0) // bottom
	b.AddQuad(a11, a01, c01, c11, 1.0) // top
	b.AddQuad(a10, a11, c11, c10, 1.0) // right
	b.AddQuad(a01, a00, c00, c01, 1.0) // left
	b.AddQuad(a00, a01, a11, a10, 1.0) // cap A
	b.AddQuad(c00, c10, c11, c01, 1.0) // cap C
}

func (b *sktpMeshBuilder) AddCylinder(a, c [3]float64, rA, rC float64, segs int, capA, capC bool) {
	if segs < 4 || (rA <= 0 && rC <= 0) {
		return
	}
	dir := sktpVecSub(c, a)
	length := sktpVecLen(dir)
	if length < 1e-6 {
		return
	}
	axis := sktpVecScale(dir, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(sktpVecDot(axis, ref)) > 0.96 {
		ref = [3]float64{1, 0, 0}
	}
	uAxis := sktpVecNorm(sktpVecCross(ref, axis))
	vAxis := sktpVecCross(axis, uAxis)
	slope := (rA - rC) / length

	ringPt := func(origin [3]float64, rad, theta float64) ([3]float64, [3]float64) {
		ct, st := math.Cos(theta), math.Sin(theta)
		radial := sktpVecAdd(sktpVecScale(uAxis, ct), sktpVecScale(vAxis, st))
		p := sktpVecAdd(origin, sktpVecScale(radial, rad))
		n := sktpVecNorm(sktpVecAdd(radial, sktpVecScale(axis, slope)))
		return p, n
	}

	for i := range segs {
		th0 := 2.0 * math.Pi * float64(i) / float64(segs)
		th1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		u0 := float32(float64(i) / float64(segs))
		u1 := float32(float64(i+1) / float64(segs))

		p00, n00 := ringPt(a, rA, th0)
		p10, n10 := ringPt(a, rA, th1)
		p01, n01 := ringPt(c, rC, th0)
		p11, n11 := ringPt(c, rC, th1)

		b.AddSmoothQuad(
			p00, p10, p11, p01,
			n00, n10, n11, n01,
			math3d.Vec2{X: u0, Y: 0},
			math3d.Vec2{X: u1, Y: 0},
			math3d.Vec2{X: u1, Y: float32(length)},
			math3d.Vec2{X: u0, Y: float32(length)},
		)
		if capA && rA > 1e-6 {
			b.AddTri(a, p10, p00, 1.0)
		}
		if capC && rC > 1e-6 {
			b.AddTri(c, p01, p11, 1.0)
		}
	}
}

// addTube sweeps a circular pipe along a 3D polyline with mitered joint rings.
func (b *sktpMeshBuilder) AddTube(pts [][3]float64, rad float64, segs int, capEnds bool) {
	if len(pts) < 2 || rad <= 0 || segs < 5 {
		return
	}
	for i := 0; i < len(pts)-1; i++ {
		b.AddCylinder(pts[i], pts[i+1], rad, rad, segs, capEnds && i == 0, capEnds && i == len(pts)-2)
		if i > 0 {
			// Joint collar sphere-cap approximation using a short overlapping cylinder ring.
			prevDir := sktpVecNorm(sktpVecSub(pts[i], pts[i-1]))
			nextDir := sktpVecNorm(sktpVecSub(pts[i+1], pts[i]))
			avg := sktpVecAdd(prevDir, nextDir)
			if sktpVecLen(avg) > 1e-4 {
				avg = sktpVecNorm(avg)
				b.AddCylinder(
					sktpVecAdd(pts[i], sktpVecScale(avg, -rad*0.45)),
					sktpVecAdd(pts[i], sktpVecScale(avg, rad*0.45)),
					rad*1.02, rad*1.02, segs, true, true,
				)
			}
		}
	}
}

// sktpAddOrientedQuad guarantees the quad normal aligns with wantDir.
func (b *sktpMeshBuilder) addOrientedQuad(a, c, d, e, wantDir [3]float64, uvScale float64) {
	cr := sktpVecCross(sktpVecSub(c, a), sktpVecSub(e, a))
	if sktpVecDot(cr, wantDir) < 0 {
		b.AddQuad(a, e, d, c, uvScale)
	} else {
		b.AddQuad(a, c, d, e, uvScale)
	}
}

func (b *sktpMeshBuilder) addOrientedTri(a, c, d, wantDir [3]float64, uvScale float64) {
	cr := sktpVecCross(sktpVecSub(c, a), sktpVecSub(d, a))
	if sktpVecDot(cr, wantDir) < 0 {
		b.AddTri(a, d, c, uvScale)
	} else {
		b.AddTri(a, c, d, uvScale)
	}
}

// addBankX builds a solid sloped bank extruded along X in [x0, x1], rising from
// y0 at zLow to y1 at zHigh, with all normals guaranteed outward.
func (b *sktpMeshBuilder) addBankX(x0, x1, y0, y1, zLow, zHigh float64) {
	if x1 < x0 {
		x0, x1 = x1, x0
	}
	if y1 <= y0 || math.Abs(zHigh-zLow) < 1e-6 || x1-x0 < 1e-6 {
		return
	}
	pL0 := [3]float64{x0, y0, zLow}
	pL1 := [3]float64{x1, y0, zLow}
	pB0 := [3]float64{x0, y0, zHigh}
	pB1 := [3]float64{x1, y0, zHigh}
	pT0 := [3]float64{x0, y1, zHigh}
	pT1 := [3]float64{x1, y1, zHigh}

	backSign := 1.0
	if zHigh < zLow {
		backSign = -1.0
	}
	// Slope face: points up (+Y) and toward zLow (-backSign in Z).
	b.addOrientedQuad(pL0, pL1, pT1, pT0, [3]float64{0, 1, -backSign}, 1.0)
	// Vertical back face at zHigh.
	b.addOrientedQuad(pB0, pB1, pT1, pT0, [3]float64{0, 0, backSign}, 1.0)
	// Flat bottom face at y0.
	b.addOrientedQuad(pL0, pL1, pB1, pB0, [3]float64{0, -1, 0}, 1.0)
	// Left (-X) and right (+X) triangular end caps.
	b.addOrientedTri(pL0, pB0, pT0, [3]float64{-1, 0, 0}, 1.0)
	b.addOrientedTri(pL1, pB1, pT1, [3]float64{1, 0, 0}, 1.0)
}

// sktpAddQuarterTransition builds a curved quarter-pipe transition extruded along X in [x0, x1].
// The transition starts tangent to yBase at zFlat and curves up to yTop at zLip.
// surfaceBuilder receives the smooth curved riding sheet; bodyBuilder receives the solid
// side walls, back wall, and bottom closure.
func sktpAddQuarterTransition(
	surfaceBuilder, bodyBuilder *sktpMeshBuilder,
	x0, x1, yBase, yTop, zFlat, zLip float64,
	segs int,
) {
	if segs < 6 || x1 <= x0 || yTop <= yBase || math.Abs(zLip-zFlat) < 1e-6 {
		return
	}
	spanZ := zLip - zFlat // signed: >0 means lip is at +Z, <0 means lip is at -Z
	absZ := math.Abs(spanZ)
	signZ := 1.0
	if spanZ < 0 {
		signZ = -1.0
	}
	rise := yTop - yBase
	// Quarter-ellipse transition: z(t) = zFlat + spanZ * sin(t), y(t) = yBase + rise * (1 - cos(t))
	// At t=0: z=zFlat, y=yBase, tangent horizontal (0, 0, signZ), normal (0, 1, 0).
	// At t=pi/2: z=zLip, y=yTop, tangent vertical (0, 1, 0), normal (0, 0, -signZ).
	curvePt := func(t float64) (z, y float64, n [3]float64) {
		st, ct := math.Sin(t), math.Cos(t)
		z = zFlat + spanZ*st
		y = yBase + rise*(1.0-ct)
		// Derivative wrt t: dz = spanZ*ct, dy = rise*st.
		// Outward normal into the riding space (+Y, -signZ):
		nz := -signZ * rise * st
		ny := absZ * ct
		n = sktpVecNorm([3]float64{0, ny, nz})
		return z, y, n
	}

	arcU := 0.0
	prevZ, prevY, prevN := curvePt(0)
	for i := 1; i <= segs; i++ {
		t := (math.Pi * 0.5) * float64(i) / float64(segs)
		curZ, curY, curN := curvePt(t)
		segLen := math.Hypot(curZ-prevZ, curY-prevY)
		nextArcU := arcU + segLen

		p0 := [3]float64{x0, prevY, prevZ}
		p1 := [3]float64{x1, prevY, prevZ}
		p2 := [3]float64{x1, curY, curZ}
		p3 := [3]float64{x0, curY, curZ}

		// Ensure riding surface winding matches smooth normal.
		cr := sktpVecCross(sktpVecSub(p1, p0), sktpVecSub(p3, p0))
		midN := sktpVecAdd(prevN, curN)
		if sktpVecDot(cr, midN) >= 0 {
			surfaceBuilder.AddSmoothQuad(
				p0, p1, p2, p3,
				prevN, prevN, curN, curN,
				math3d.Vec2{X: float32(x0), Y: float32(arcU)},
				math3d.Vec2{X: float32(x1), Y: float32(arcU)},
				math3d.Vec2{X: float32(x1), Y: float32(nextArcU)},
				math3d.Vec2{X: float32(x0), Y: float32(nextArcU)},
			)
		} else {
			surfaceBuilder.AddSmoothQuad(
				p0, p3, p2, p1,
				prevN, curN, curN, prevN,
				math3d.Vec2{X: float32(x0), Y: float32(arcU)},
				math3d.Vec2{X: float32(x0), Y: float32(nextArcU)},
				math3d.Vec2{X: float32(x1), Y: float32(nextArcU)},
				math3d.Vec2{X: float32(x1), Y: float32(arcU)},
			)
		}

		// Solid side-wall vertical strips under the curve on x0 (-X) and x1 (+X).
		bPrev0 := [3]float64{x0, yBase, prevZ}
		bCur0 := [3]float64{x0, yBase, curZ}
		bodyBuilder.addOrientedQuad(bPrev0, bCur0, p3, p0, [3]float64{-1, 0, 0}, 1.0)

		bPrev1 := [3]float64{x1, yBase, prevZ}
		bCur1 := [3]float64{x1, yBase, curZ}
		bodyBuilder.addOrientedQuad(bPrev1, bCur1, p2, p1, [3]float64{1, 0, 0}, 1.0)

		prevZ, prevY, prevN = curZ, curY, curN
		arcU = nextArcU
	}

	// Back vertical face at zLip and flat bottom closure at yBase.
	bodyBuilder.addOrientedQuad(
		[3]float64{x0, yBase, zLip},
		[3]float64{x1, yBase, zLip},
		[3]float64{x1, yTop, zLip},
		[3]float64{x0, yTop, zLip},
		[3]float64{0, 0, signZ}, 1.0,
	)
	bodyBuilder.addOrientedQuad(
		[3]float64{x0, yBase, zFlat},
		[3]float64{x1, yBase, zFlat},
		[3]float64{x1, yBase, zLip},
		[3]float64{x0, yBase, zLip},
		[3]float64{0, -1, 0}, 1.0,
	)
}

func (b *sktpMeshBuilder) ScaleShift(sx, sy, sz, dy float64) {
	invX, invY, invZ := 1.0/sx, 1.0/sy, 1.0/sz
	for i := range b.pos {
		b.pos[i] = math3d.Vec3{
			X: float32(float64(b.pos[i].X) * sx),
			Y: float32(float64(b.pos[i].Y)*sy + dy),
			Z: float32(float64(b.pos[i].Z) * sz),
		}
		n := [3]float64{
			float64(b.nrm[i].X) * invX,
			float64(b.nrm[i].Y) * invY,
			float64(b.nrm[i].Z) * invZ,
		}
		b.nrm[i] = sktpToVec3(sktpVecNorm(n))
	}
}

func sktpSetBoundsY(bs *sktpBuilderSet) (float64, float64) {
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

func sktpAppendMesh(dst, src *sktpMeshBuilder, offset [3]float64, rx, ry, rz, scale float64) {
	if len(src.pos) == 0 || len(src.idx) == 0 {
		return
	}
	base := uint32(len(dst.pos))
	for i := range src.pos {
		p := [3]float64{float64(src.pos[i].X) * scale, float64(src.pos[i].Y) * scale, float64(src.pos[i].Z) * scale}
		rp := sktpVecAdd(offset, sktpRotEuler(p, rx, ry, rz))
		n := [3]float64{float64(src.nrm[i].X), float64(src.nrm[i].Y), float64(src.nrm[i].Z)}
		rn := sktpVecNorm(sktpRotEuler(n, rx, ry, rz))
		dst.pos = append(dst.pos, sktpToVec3(rp))
		dst.nrm = append(dst.nrm, sktpToVec3(rn))
		dst.uv = append(dst.uv, src.uv[i])
	}
	for _, id := range src.idx {
		dst.idx = append(dst.idx, base+id)
	}
}

func sktpAppendSet(dst, src *sktpBuilderSet, offset [3]float64, rx, ry, rz, scale float64) {
	dAll := dst.AllBuilders()
	sAll := src.AllBuilders()
	for i := range dAll {
		sktpAppendMesh(dAll[i], sAll[i], offset, rx, ry, rz, scale)
	}
}

// sktpComputeTangents computes unit-length glTF-convention tangents (xyz + handedness w)
// on mesh from its positions, normals, UVs, and triangle indices.
func sktpComputeTangents(m *render3d.Mesh) {
	if n := len(m.Positions); n > 0 && len(m.Normals) == n && len(m.UVs) == n && GenerateGLTFAwareTangents(m) == nil {
		return
	}
	n := len(m.Positions)
	if n == 0 || len(m.Normals) != n || len(m.UVs) != n {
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
		w0, w1, w2 := m.UVs[i0], m.UVs[i1], m.UVs[i2]

		x1 := float64(p1.X - p0.X)
		y1 := float64(p1.Y - p0.Y)
		z1 := float64(p1.Z - p0.Z)
		x2 := float64(p2.X - p0.X)
		y2 := float64(p2.Y - p0.Y)
		z2 := float64(p2.Z - p0.Z)

		s1 := float64(w1.X - w0.X)
		t1 := float64(w1.Y - w0.Y)
		s2 := float64(w2.X - w0.X)
		t2 := float64(w2.Y - w0.Y)

		det := s1*t2 - s2*t1
		if math.Abs(det) < 1e-12 {
			continue
		}
		r := 1.0 / det
		sdir := [3]float64{(t2*x1 - t1*x2) * r, (t2*y1 - t1*y2) * r, (t2*z1 - t1*z2) * r}
		tdir := [3]float64{(s1*x2 - s2*x1) * r, (s1*y2 - s2*y1) * r, (s1*z2 - s2*z1) * r}

		for _, vi := range [3]uint32{i0, i1, i2} {
			tan1[vi] = sktpVecAdd(tan1[vi], sdir)
			tan2[vi] = sktpVecAdd(tan2[vi], tdir)
		}
	}

	tangents := make([]math3d.Vec4, n)
	for i := range n {
		nrm := [3]float64{float64(m.Normals[i].X), float64(m.Normals[i].Y), float64(m.Normals[i].Z)}
		nrm = sktpVecNorm(nrm)
		t := tan1[i]
		// Gram-Schmidt orthogonalize.
		proj := sktpVecSub(t, sktpVecScale(nrm, sktpVecDot(nrm, t)))
		if sktpVecLen(proj) < 1e-9 {
			ref := [3]float64{1, 0, 0}
			if math.Abs(sktpVecDot(nrm, ref)) > 0.9 {
				ref = [3]float64{0, 0, 1}
			}
			proj = sktpVecCross(ref, nrm)
		}
		proj = sktpVecNorm(proj)
		w := float32(1.0)
		if sktpVecDot(sktpVecCross(nrm, proj), tan2[i]) < 0 {
			w = -1.0
		}
		tangents[i] = math3d.Vec4{
			X: float32(proj[0]),
			Y: float32(proj[1]),
			Z: float32(proj[2]),
			W: w,
		}
	}
	m.Tangents = tangents
}

// -----------------------------------------------------------------------------
// Public Builder & GLB Writer
// -----------------------------------------------------------------------------

// BuildSkateparkKit generates a procedural urban skatepark prop as a multi-material
// scenemodel.Built resting flush on y = 0 with outward unit normals, UVs, and tangents.
func BuildSkateparkKit(opts SkateparkOptions) (*scenemodel.Built, SkateparkReport, error) {
	norm, err := sktpResolveOptions(opts)
	if err != nil {
		return nil, SkateparkReport{}, err
	}

	rng := sktpNewRNG(norm.seed)
	var bs sktpBuilderSet

	switch norm.kind {
	case SkateparkHalfPipe:
		sktpBuildHalfPipe(&bs, norm.defDims.w, norm.defDims.d, norm.defDims.h, rng)
	case SkateparkQuarterRamp:
		sktpBuildQuarterRamp(&bs, norm.defDims.w, norm.defDims.d, norm.defDims.h, rng)
	case SkateparkGrindRail:
		sktpBuildGrindRail(&bs, norm.defDims.w, norm.defDims.d, norm.defDims.h, rng)
	case SkateparkFunboxLedge:
		sktpBuildFunboxLedge(&bs, norm.defDims.w, norm.defDims.d, norm.defDims.h, rng)
	case SkateparkBowlCorner:
		sktpBuildBowlCorner(&bs, norm.defDims.w, norm.defDims.d, norm.defDims.h, rng)
	case SkateparkGraffitiWall:
		sktpBuildGraffitiWall(&bs, norm.defDims.w, norm.defDims.d, norm.defDims.h, rng)
	case SkateparkBleacherBench:
		sktpBuildBleacherBench(&bs, norm.defDims.w, norm.defDims.d, norm.defDims.h, rng)
	case SkateparkPlaza:
		sktpBuildSkatePlaza(&bs, norm.defDims.w, norm.defDims.d, norm.defDims.h, rng)
	}

	sx := norm.width / norm.defDims.w
	sy := norm.height / norm.defDims.h
	sz := norm.depth / norm.defDims.d

	minY, _ := sktpSetBoundsY(&bs)
	dy := 0.0
	if !math.IsInf(minY, 0) {
		dy = -minY * sy
	}
	for _, b := range bs.AllBuilders() {
		b.ScaleShift(sx, sy, sz, dy)
	}

	// Pick seed-varied street-art and rail accent hues while keeping materials realistic.
	railPalettes := [][3]float32{
		{0.76, 0.16, 0.13}, // scuffed urban red
		{0.84, 0.42, 0.08}, // safety orange
		{0.11, 0.48, 0.56}, // weathered teal
		{0.18, 0.34, 0.68}, // street cobalt
	}
	artPrimaryPalettes := [][3]float32{
		{0.10, 0.58, 0.74}, // electric cyan
		{0.78, 0.18, 0.46}, // urban magenta
		{0.16, 0.64, 0.38}, // spray emerald
		{0.34, 0.24, 0.74}, // street violet
	}
	artAccentPalettes := [][3]float32{
		{0.92, 0.72, 0.12}, // stencil gold
		{0.94, 0.38, 0.14}, // graffiti tangerine
		{0.84, 0.88, 0.16}, // acid lime
		{0.92, 0.22, 0.28}, // crimson tag
	}
	palIdx := int(uint64(norm.seed) % uint64(len(railPalettes)))
	railRGB := railPalettes[palIdx]
	artPrimRGB := artPrimaryPalettes[(palIdx+1)%len(artPrimaryPalettes)]
	artAccRGB := artAccentPalettes[(palIdx+2)%len(artAccentPalettes)]

	type sktpSlot struct {
		name      string
		builder   *sktpMeshBuilder
		color     math3d.Vec4
		roughness float32
		metallic  float32
	}

	slots := []sktpSlot{
		{
			name:      "troweled_concrete",
			builder:   &bs.concrete,
			color:     math3d.Vec4{X: 0.62, Y: 0.61, Z: 0.58, W: 1.0},
			roughness: 0.72,
			metallic:  0.00,
		},
		{
			name:      "birch_ply_deck",
			builder:   &bs.birchPly,
			color:     math3d.Vec4{X: 0.76, Y: 0.64, Z: 0.46, W: 1.0},
			roughness: 0.56,
			metallic:  0.00,
		},
		{
			name:      "galvanized_steel",
			builder:   &bs.galvSteel,
			color:     math3d.Vec4{X: 0.73, Y: 0.76, Z: 0.79, W: 1.0},
			roughness: 0.30,
			metallic:  0.88,
		},
		{
			name:      "scuffed_painted_rail",
			builder:   &bs.paintRail,
			color:     math3d.Vec4{X: railRGB[0], Y: railRGB[1], Z: railRGB[2], W: 1.0},
			roughness: 0.42,
			metallic:  0.24,
		},
		{
			name:      "street_art_panel",
			builder:   &bs.artPrimary,
			color:     math3d.Vec4{X: artPrimRGB[0], Y: artPrimRGB[1], Z: artPrimRGB[2], W: 1.0},
			roughness: 0.52,
			metallic:  0.04,
		},
		{
			name:      "street_art_accent",
			builder:   &bs.artAccent,
			color:     math3d.Vec4{X: artAccRGB[0], Y: artAccRGB[1], Z: artAccRGB[2], W: 1.0},
			roughness: 0.48,
			metallic:  0.05,
		},
		{
			name:      "anodized_aluminum",
			builder:   &bs.aluminum,
			color:     math3d.Vec4{X: 0.78, Y: 0.80, Z: 0.83, W: 1.0},
			roughness: 0.26,
			metallic:  0.90,
		},
		{
			name:      "dark_rubber_trim",
			builder:   &bs.rubberTrim,
			color:     math3d.Vec4{X: 0.12, Y: 0.13, Z: 0.14, W: 1.0},
			roughness: 0.88,
			metallic:  0.02,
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
		sktpComputeTangents(&mesh)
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
		return nil, SkateparkReport{}, fmt.Errorf("skatepark: kind %q produced no geometry", norm.kind)
	}

	nodeName := "skatepark_" + strings.ReplaceAll(string(norm.kind), "-", "_")
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, SkateparkReport{}, err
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

	report := SkateparkReport{
		Kind:        norm.kind,
		Width:       bounds.Max[0] - bounds.Min[0],
		Depth:       bounds.Max[2] - bounds.Min[2],
		Height:      bounds.Max[1] - bounds.Min[1],
		Seed:        norm.seed,
		Meshes:      len(built.Drawables),
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Materials:   usedMats,
		Bounds:      bounds,
		HasUVs:      hasUVs,
		HasTangents: hasTangents,
	}

	return built, report, nil
}

// WriteSkateparkGLB builds the requested skatepark prop and writes it atomically to path.
func WriteSkateparkGLB(path string, opts SkateparkOptions) (SkateparkReport, error) {
	if strings.TrimSpace(path) == "" {
		return SkateparkReport{}, fmt.Errorf("skatepark: output path is required")
	}
	built, report, err := BuildSkateparkKit(opts)
	if err != nil {
		return SkateparkReport{}, err
	}
	glbBytes, glbRep, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return SkateparkReport{}, fmt.Errorf("skatepark: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return SkateparkReport{}, err
	}
	if err := sktpWriteFileAtomic(path, glbBytes); err != nil {
		return SkateparkReport{}, err
	}
	report.File = path
	report.Bytes = len(glbBytes)
	report.Meshes = glbRep.Meshes
	return report, nil
}

func sktpWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".skatepark-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}

// -----------------------------------------------------------------------------
// 1. half-pipe: Symmetrical mini-ramp / vert half-pipe with coping & guardrails
// -----------------------------------------------------------------------------

func sktpBuildHalfPipe(bs *sktpBuilderSet, w, d, h float64, rng *sktpRNG) {
	hw := w * 0.5
	hd := d * 0.5
	baseH := 0.14
	deckDepth := d * 0.14
	transSpan := d * 0.24
	flatHalf := hd - deckDepth - transSpan
	rampH := h * 0.66
	railH := h - rampH

	// Concrete foundation plinth and birch-ply flat-bottom riding surface.
	bs.concrete.AddBox(-hw, 0, -hd, hw, baseH, hd)
	bs.birchPly.AddBox(-hw+0.04, baseH, -flatHalf, hw-0.04, baseH+0.03, flatHalf)
	// Rubber edge trim strips along flat-bottom sides.
	bs.rubberTrim.AddBox(-hw, baseH, -flatHalf, -hw+0.05, baseH+0.045, flatHalf)
	bs.rubberTrim.AddBox(hw-0.05, baseH, -flatHalf, hw, baseH+0.045, flatHalf)

	// Build both symmetrical quarter-pipe ends (+Z and -Z).
	for _, sign := range [2]float64{-1, 1} {
		zFlat := sign * flatHalf
		zLip := sign * (flatHalf + transSpan)
		zOuter := sign * hd

		// Curved transition riding sheet (birch ply) and structural concrete body.
		sktpAddQuarterTransition(&bs.birchPly, &bs.concrete, -hw, hw, baseH, rampH, zFlat, zLip, 14)

		// Elevated top platform deck behind the lip.
		zA, zB := zLip, zOuter
		if zA > zB {
			zA, zB = zB, zA
		}
		bs.concrete.AddBox(-hw, baseH, zA, hw, rampH-0.05, zB)
		bs.birchPly.AddBox(-hw, rampH-0.05, zA, hw, rampH, zB)

		// Galvanized steel coping pipe flush along the lip.
		copingR := 0.045
		bs.galvSteel.AddCylinder(
			[3]float64{-hw - 0.02, rampH + copingR*0.25, zLip - sign*copingR*0.15},
			[3]float64{hw + 0.02, rampH + copingR*0.25, zLip - sign*copingR*0.15},
			copingR, copingR, 14, true, true,
		)
		// Dark rubber coping end-caps / trim collars.
		bs.rubberTrim.AddCylinder(
			[3]float64{-hw - 0.04, rampH + copingR*0.25, zLip - sign*copingR*0.15},
			[3]float64{-hw, rampH + copingR*0.25, zLip - sign*copingR*0.15},
			copingR*1.12, copingR*1.12, 12, true, true,
		)
		bs.rubberTrim.AddCylinder(
			[3]float64{hw, rampH + copingR*0.25, zLip - sign*copingR*0.15},
			[3]float64{hw + 0.04, rampH + copingR*0.25, zLip - sign*copingR*0.15},
			copingR*1.12, copingR*1.12, 12, true, true,
		)

		// Rear structural timber/steel ribs on outer wall.
		ribCount := 4
		for i := range ribCount {
			rx := -hw + 0.35 + (w-0.70)*float64(i)/float64(ribCount-1)
			bs.galvSteel.AddBox(rx-0.04, baseH, zOuter-sign*0.08, rx+0.04, rampH, zOuter+sign*0.02)
		}

		// Street-art graphic accent stripes on the outer side walls.
		stripeY0 := baseH + (rampH-baseH)*0.22
		stripeY1 := baseH + (rampH-baseH)*0.68
		bs.artPrimary.AddBox(-hw-0.018, stripeY0, zA+0.12, -hw, stripeY1, zB-0.12)
		bs.artAccent.AddBox(hw, stripeY0+0.10, zA+0.16, hw+0.018, stripeY1-0.08, zB-0.16)

		// Safety guardrail along rear edge of top deck.
		guardZ := zOuter - sign*0.07
		postCount := 4
		for i := range postCount {
			px := -hw + 0.14 + (w-0.28)*float64(i)/float64(postCount-1)
			bs.galvSteel.AddCylinder(
				[3]float64{px, rampH, guardZ},
				[3]float64{px, rampH + railH, guardZ},
				0.024, 0.024, 10, false, true,
			)
			// Bolted flange foot.
			bs.rubberTrim.AddBox(px-0.05, rampH, guardZ-0.05, px+0.05, rampH+0.025, guardZ+0.05)
		}
		// Top & mid horizontal guardrails.
		bs.paintRail.AddCylinder(
			[3]float64{-hw + 0.12, rampH + railH - 0.02, guardZ},
			[3]float64{hw - 0.12, rampH + railH - 0.02, guardZ},
			0.026, 0.026, 10, true, true,
		)
		bs.galvSteel.AddCylinder(
			[3]float64{-hw + 0.12, rampH + railH*0.52, guardZ},
			[3]float64{hw - 0.12, rampH + railH*0.52, guardZ},
			0.018, 0.018, 8, true, true,
		)
	}

	// Optional seed-varied side deck sticker/stencil plaque on the flat-bottom apron.
	plaqueZ := rng.RangeF(-flatHalf*0.35, flatHalf*0.35)
	bs.artAccent.AddBox(-hw-0.014, 0.03, plaqueZ-0.42, -hw, baseH-0.02, plaqueZ+0.42)
}

// -----------------------------------------------------------------------------
// 2. quarter-ramp: Single quarter-pipe ramp with steel coping & roll-in deck
// -----------------------------------------------------------------------------

func sktpBuildQuarterRamp(bs *sktpBuilderSet, w, d, h float64, rng *sktpRNG) {
	hw := w * 0.5
	hd := d * 0.5
	baseH := 0.08
	deckDepth := d * 0.26
	transSpan := d * 0.64
	toeSpan := d - deckDepth - transSpan
	rampH := h * 0.72
	railH := h - rampH

	zToe := -hd
	zFlat := -hd + toeSpan
	zLip := zFlat + transSpan
	zBack := hd

	// Beveled galvanized steel entry toe-plate at ground level.
	bs.galvSteel.addBankX(-hw, hw, 0, baseH, zToe, zFlat)
	bs.rubberTrim.AddBox(-hw, 0, zToe-0.02, hw, 0.018, zToe+0.04)

	// Curved transition sheet (birch ply) and concrete structural mass.
	sktpAddQuarterTransition(&bs.birchPly, &bs.concrete, -hw, hw, 0, rampH, zFlat, zLip, 14)

	// Top deck behind the lip.
	bs.concrete.AddBox(-hw, 0, zLip, hw, rampH-0.05, zBack)
	bs.birchPly.AddBox(-hw, rampH-0.05, zLip, hw, rampH, zBack)

	// Lip coping pipe.
	copingR := 0.042
	bs.galvSteel.AddCylinder(
		[3]float64{-hw - 0.02, rampH + copingR*0.2, zLip - copingR*0.15},
		[3]float64{hw + 0.02, rampH + copingR*0.2, zLip - copingR*0.15},
		copingR, copingR, 14, true, true,
	)
	bs.rubberTrim.AddCylinder(
		[3]float64{-hw - 0.045, rampH + copingR*0.2, zLip - copingR*0.15},
		[3]float64{-hw - 0.01, rampH + copingR*0.2, zLip - copingR*0.15},
		copingR*1.12, copingR*1.12, 10, true, true,
	)
	bs.rubberTrim.AddCylinder(
		[3]float64{hw + 0.01, rampH + copingR*0.2, zLip - copingR*0.15},
		[3]float64{hw + 0.045, rampH + copingR*0.2, zLip - copingR*0.15},
		copingR*1.12, copingR*1.12, 10, true, true,
	)

	// Rear deck guardrail.
	guardZ := zBack - 0.06
	for i := range 3 {
		px := -hw + 0.16 + (w-0.32)*float64(i)/2.0
		bs.galvSteel.AddCylinder([3]float64{px, rampH, guardZ}, [3]float64{px, rampH + railH, guardZ}, 0.022, 0.022, 10, false, true)
	}
	bs.paintRail.AddCylinder([3]float64{-hw + 0.14, rampH + railH - 0.02, guardZ}, [3]float64{hw - 0.14, rampH + railH - 0.02, guardZ}, 0.024, 0.024, 10, true, true)
	bs.galvSteel.AddCylinder([3]float64{-hw + 0.14, rampH + railH*0.5, guardZ}, [3]float64{hw - 0.14, rampH + railH*0.5, guardZ}, 0.016, 0.016, 8, true, true)

	// Decorative street-art panels on sides and back.
	tilt := rng.RangeF(-0.04, 0.04)
	bs.artPrimary.AddBox(-hw-0.018, rampH*0.25, zLip+0.05, -hw, rampH*0.78, zBack-0.08)
	bs.artAccent.AddOrientedBox([3]float64{hw + 0.012, rampH * 0.52, (zLip + zBack) * 0.5}, [3]float64{0.022, rampH * 0.44, deckDepth * 0.72}, tilt, 0, 0)
	bs.artPrimary.AddBox(-hw*0.65, rampH*0.22, zBack, hw*0.65, rampH*0.76, zBack+0.02)
}

// -----------------------------------------------------------------------------
// 3. grind-rail: Street flatbar / kinked round grind rail with bolted feet
// -----------------------------------------------------------------------------

func sktpBuildGrindRail(bs *sktpBuilderSet, w, d, h float64, rng *sktpRNG) {
	hd := d * 0.5
	hw := w * 0.5
	kinked := rng.intN(2) == 1
	railR := 0.032

	// Base height and profile points along Z.
	var pts [][3]float64
	var posts [][2]float64 // (z, topY)
	if kinked {
		lowH := h * 0.62
		pts = [][3]float64{
			{0, lowH, -hd + 0.06},
			{0, lowH, -hd * 0.28},
			{0, h - railR, hd * 0.16},
			{0, h - railR, hd - 0.06},
		}
		posts = [][2]float64{
			{-hd + 0.18, lowH},
			{-hd * 0.28, lowH},
			{hd * 0.16, h - railR},
			{hd - 0.18, h - railR},
		}
	} else {
		topY := h - railR
		pts = [][3]float64{
			{0, topY, -hd + 0.06},
			{0, topY, hd - 0.06},
		}
		posts = [][2]float64{
			{-hd + 0.22, topY},
			{0, topY},
			{hd - 0.22, topY},
		}
	}

	// Main scuffed painted top rail.
	bs.paintRail.AddTube(pts, railR, 14, true)
	// Galvanized steel wear-strip collar sleeves near the middle where boards grind.
	bs.galvSteel.AddCylinder(
		[3]float64{0, pts[len(pts)-1][1], -0.22},
		[3]float64{0, pts[len(pts)-1][1], 0.22},
		railR*1.03, railR*1.03, 14, false, false,
	)

	// Stanchions, gussets, wide anti-tip steel feet, and rubber floor pads.
	for _, p := range posts {
		pz, py := p[0], p[1]
		// Rubber pad resting on y=0.
		bs.rubberTrim.AddBox(-hw, 0, pz-0.08, hw, 0.022, pz+0.08)
		// Steel cross-foot plate.
		bs.galvSteel.AddBox(-hw*0.92, 0.022, pz-0.065, hw*0.92, 0.048, pz+0.065)
		// Anchor bolts at left & right ends of foot.
		bs.rubberTrim.AddCylinder([3]float64{-hw * 0.72, 0.048, pz}, [3]float64{-hw * 0.72, 0.068, pz}, 0.018, 0.018, 6, false, true)
		bs.rubberTrim.AddCylinder([3]float64{hw * 0.72, 0.048, pz}, [3]float64{hw * 0.72, 0.068, pz}, 0.018, 0.018, 6, false, true)
		// Vertical rectangular stanchion leg.
		bs.paintRail.AddBox(-0.028, 0.048, pz-0.028, 0.028, py-railR*0.6, pz+0.028)
		// Welded side gusset braces.
		bs.galvSteel.AddBeamBetween([3]float64{-hw * 0.48, 0.048, pz}, [3]float64{-0.025, py * 0.55, pz}, 0.024, 0.024)
		bs.galvSteel.AddBeamBetween([3]float64{hw * 0.48, 0.048, pz}, [3]float64{0.025, py * 0.55, pz}, 0.024, 0.024)
	}
}

// -----------------------------------------------------------------------------
// 4. funbox-ledge: Multi-feature street funbox with banks, hubba ledge & rail
// -----------------------------------------------------------------------------

func sktpBuildFunboxLedge(bs *sktpBuilderSet, w, d, h float64, rng *sktpRNG) {
	hw := w * 0.5
	hd := d * 0.5
	deckH := h * 0.68
	ledgeH := h
	centerHalfZ := d * 0.22
	bankSpanZ := hd - centerHalfZ

	// Central troweled concrete platform.
	bs.concrete.AddBox(-hw, 0, -centerHalfZ, hw, deckH, centerHalfZ)

	// Opposite sloped concrete banks along -Z and +Z.
	bs.concrete.addBankX(-hw, hw, 0, deckH, -hd, -centerHalfZ)
	bs.concrete.addBankX(-hw, hw, 0, deckH, hd, centerHalfZ)

	// Galvanized steel floor transition plates at both bank bases.
	bs.galvSteel.AddBox(-hw, 0, -hd-0.06, hw, 0.016, -hd+0.08)
	bs.galvSteel.AddBox(-hw, 0, hd-0.08, hw, 0.016, hd+0.06)

	// Stepped hubba grind ledge running along the +X side of the funbox.
	ledgeW := w * 0.24
	lx0, lx1 := hw-ledgeW, hw
	bs.concrete.AddBox(lx0, deckH, -centerHalfZ, lx1, ledgeH, centerHalfZ)
	bs.concrete.addBankX(lx0, lx1, deckH*0.25, ledgeH, -hd+bankSpanZ*0.18, -centerHalfZ)
	bs.concrete.addBankX(lx0, lx1, deckH*0.25, ledgeH, hd-bankSpanZ*0.18, centerHalfZ)

	// Galvanized steel angle-iron coping along the hubba ledge top edges.
	bs.galvSteel.AddBox(lx0-0.015, ledgeH-0.04, -centerHalfZ-0.01, lx0+0.04, ledgeH+0.012, centerHalfZ+0.01)
	bs.galvSteel.AddBox(lx1-0.04, ledgeH-0.04, -centerHalfZ-0.01, lx1+0.015, ledgeH+0.012, centerHalfZ+0.01)
	// Angled coping beams down the hubba slopes.
	bs.galvSteel.AddBeamBetween(
		[3]float64{lx0 + 0.015, deckH*0.25 + 0.01, -hd + bankSpanZ*0.18},
		[3]float64{lx0 + 0.015, ledgeH + 0.005, -centerHalfZ},
		0.042, 0.036,
	)
	bs.galvSteel.AddBeamBetween(
		[3]float64{lx0 + 0.015, ledgeH + 0.005, centerHalfZ},
		[3]float64{lx0 + 0.015, deckH*0.25 + 0.01, hd - bankSpanZ*0.18},
		0.042, 0.036,
	)

	// Down-flat-down scuffed painted rail along the -X side of the funbox.
	railX := -hw + w*0.20 + rng.RangeF(-0.08, 0.08)
	railTopY := deckH + 0.34
	railPts := [][3]float64{
		{railX, 0.30, -hd + bankSpanZ*0.22},
		{railX, railTopY, -centerHalfZ},
		{railX, railTopY, centerHalfZ},
		{railX, 0.30, hd - bankSpanZ*0.22},
	}
	bs.paintRail.AddTube(railPts, 0.028, 12, true)
	for _, rp := range railPts {
		footY := deckH
		if math.Abs(rp[2]) > centerHalfZ+0.01 {
			t := (hd - math.Abs(rp[2])) / bankSpanZ
			footY = deckH * sktpClamp(t, 0.05, 1.0)
		}
		bs.galvSteel.AddCylinder([3]float64{rp[0], footY, rp[2]}, [3]float64{rp[0], rp[1], rp[2]}, 0.022, 0.022, 8, false, false)
	}

	// Dark rubber expansion joint strips across the top table.
	bs.rubberTrim.AddBox(-hw, deckH-0.005, -centerHalfZ-0.015, lx0, deckH+0.008, -centerHalfZ+0.015)
	bs.rubberTrim.AddBox(-hw, deckH-0.005, centerHalfZ-0.015, lx0, deckH+0.008, centerHalfZ+0.015)

	// Street-art side panel on the -X face.
	bs.artPrimary.AddBox(-hw-0.015, 0.14, -centerHalfZ*0.85, -hw, deckH-0.08, centerHalfZ*0.85)
	bs.artAccent.AddBox(hw, 0.14, -centerHalfZ*0.80, hw+0.015, ledgeH-0.12, centerHalfZ*0.80)
}

// -----------------------------------------------------------------------------
// 5. bowl-corner: Curved 90-degree concrete skate bowl pocket with pool coping
// -----------------------------------------------------------------------------

func sktpBuildBowlCorner(bs *sktpBuilderSet, w, d, h float64, rng *sktpRNG) {
	hw := w * 0.5
	hd := d * 0.5
	floorH := 0.10
	deckW := min(w, d) * 0.22
	transR := min(w, d) - deckW - 0.35
	if transR < 1.2 {
		transR = min(w, d) * 0.55
	}
	rise := h - floorH

	// Base flat concrete slab under the entire footprint.
	bs.concrete.AddBox(-hw, 0, -hd, hw, floorH, hd)

	// The 90-degree bowl corner sweeps around pivot (px, pz) = (-hw + deckW + transR, -hd + deckW + transR)
	// with angles theta in [pi, 3*pi/2] so the concave pocket faces (+X, +Z) and the high outer
	// walls sit along -X and -Z.
	px := -hw + deckW + transR
	pz := -hd + deckW + transR

	thetaSegs := 16
	phiSegs := 12

	// Helper: point & inward-upward normal on the swept quarter-pipe pocket.
	// phi in [0, pi/2]: 0 = floor tangent at radius 0 from pivot? Actually:
	// Radial distance from (px, pz) to lip is transR.
	// At phi=0 (inner flat edge): r = transR * (1 - 1) = 0? Better:
	// Let inner flat radius rFlat = transR * 0.22, transition span spanR = transR - rFlat.
	// r(phi) = rFlat + spanR * sin(phi), y(phi) = floorH + rise * (1 - cos(phi)).
	rFlat := transR * 0.20
	spanR := transR - rFlat

	surfPt := func(theta, phi float64) ([3]float64, [3]float64) {
		ct, st := math.Cos(theta), math.Sin(theta)
		sp, cp := math.Sin(phi), math.Cos(phi)
		r := rFlat + spanR*sp
		x := px + r*ct
		z := pz + r*st
		y := floorH + rise*(1.0-cp)
		// Normal points inward toward (px, pz) and upward (+Y):
		// dr/dphi = spanR*cp, dy/dphi = rise*sp => inward radial component = -rise*sp, vertical = spanR*cp.
		n := sktpVecNorm([3]float64{-rise * sp * ct, spanR * cp, -rise * sp * st})
		return [3]float64{x, y, z}, n
	}

	// Build smooth concave concrete bowl shell & outer backing walls.
	for i := range thetaSegs {
		th0 := math.Pi + (math.Pi*0.5)*float64(i)/float64(thetaSegs)
		th1 := math.Pi + (math.Pi*0.5)*float64(i+1)/float64(thetaSegs)
		u0 := float32(float64(i) / float64(thetaSegs))
		u1 := float32(float64(i+1) / float64(thetaSegs))

		for j := range phiSegs {
			ph0 := (math.Pi * 0.5) * float64(j) / float64(phiSegs)
			ph1 := (math.Pi * 0.5) * float64(j+1) / float64(phiSegs)
			v0 := float32(float64(j) / float64(phiSegs))
			v1 := float32(float64(j+1) / float64(phiSegs))

			p00, n00 := surfPt(th0, ph0)
			p10, n10 := surfPt(th1, ph0)
			p11, n11 := surfPt(th1, ph1)
			p01, n01 := surfPt(th0, ph1)

			// Pick tile band material right below the coping (top 2 phi rings).
			target := &bs.concrete
			if j == phiSegs-1 {
				target = &bs.artPrimary
			} else if j == phiSegs-2 && (i+rng.intN(1))%2 == 0 {
				target = &bs.artAccent
			}

			midN := sktpVecAdd(sktpVecAdd(n00, n10), sktpVecAdd(n11, n01))
			cr := sktpVecCross(sktpVecSub(p10, p00), sktpVecSub(p01, p00))
			if sktpVecDot(cr, midN) >= 0 {
				target.AddSmoothQuad(
					p00, p10, p11, p01,
					n00, n10, n11, n01,
					math3d.Vec2{X: u0 * 3, Y: v0 * 2},
					math3d.Vec2{X: u1 * 3, Y: v0 * 2},
					math3d.Vec2{X: u1 * 3, Y: v1 * 2},
					math3d.Vec2{X: u0 * 3, Y: v1 * 2},
				)
			} else {
				target.AddSmoothQuad(
					p00, p01, p11, p10,
					n00, n01, n11, n10,
					math3d.Vec2{X: u0 * 3, Y: v0 * 2},
					math3d.Vec2{X: u0 * 3, Y: v1 * 2},
					math3d.Vec2{X: u1 * 3, Y: v1 * 2},
					math3d.Vec2{X: u1 * 3, Y: v0 * 2},
				)
			}

			// Close the two open radial end-caps at theta=pi (-X side) and theta=3*pi/2 (-Z side).
			if i == 0 {
				b0 := [3]float64{p00[0], floorH, p00[2]}
				b1 := [3]float64{p01[0], floorH, p01[2]}
				bs.concrete.addOrientedQuad(b0, b1, p01, p00, [3]float64{0, 0, 1}, 1.0)
			}
			if i == thetaSegs-1 {
				b0 := [3]float64{p10[0], floorH, p10[2]}
				b1 := [3]float64{p11[0], floorH, p11[2]}
				bs.concrete.addOrientedQuad(b0, b1, p11, p10, [3]float64{1, 0, 0}, 1.0)
			}
		}

		// Top deck concrete fill from lip arc out to the rectangular outer perimeter (-hw, -hd).
		lip0, _ := surfPt(th0, math.Pi*0.5)
		lip1, _ := surfPt(th1, math.Pi*0.5)
		out0 := sktpBowlOuterCornerPt(th0, -hw, -hd, px, pz)
		out1 := sktpBowlOuterCornerPt(th1, -hw, -hd, px, pz)
		out0[1] = h
		out1[1] = h
		bs.concrete.addOrientedQuad(lip0, lip1, out1, out0, [3]float64{0, 1, 0}, 1.0)

		// Ends of the deck block between the lip and the outer wall, beside the end-caps of the transition.
		if i == 0 {
			bs.concrete.addOrientedQuad([3]float64{lip0[0], floorH, lip0[2]}, [3]float64{out0[0], floorH, out0[2]}, out0, lip0, [3]float64{0, 0, 1}, 1.0)
		}
		if i == thetaSegs-1 {
			bs.concrete.addOrientedQuad([3]float64{lip1[0], floorH, lip1[2]}, [3]float64{out1[0], floorH, out1[2]}, out1, lip1, [3]float64{1, 0, 0}, 1.0)
		}

		// Outer vertical perimeter wall down to y=0.
		out0B := [3]float64{out0[0], 0, out0[2]}
		out1B := [3]float64{out1[0], 0, out1[2]}
		outDir := sktpVecNorm([3]float64{out0[0] + out1[0] - 2*px, 0, out0[2] + out1[2] - 2*pz})
		bs.concrete.addOrientedQuad(out0B, out1B, out1, out0, outDir, 1.0)
	}

	// Curved galvanized steel pool coping pipe along the 90-degree lip.
	copingPts := make([][3]float64, thetaSegs+1)
	for i := 0; i <= thetaSegs; i++ {
		th := math.Pi + (math.Pi*0.5)*float64(i)/float64(thetaSegs)
		p, _ := surfPt(th, math.Pi*0.5)
		copingPts[i] = [3]float64{p[0], h + 0.015, p[2]}
	}
	bs.galvSteel.AddTube(copingPts, 0.048, 12, true)

	// Dark rubber safety curb along outer back edges of the bowl deck.
	bs.rubberTrim.AddBox(-hw, h, -hd, -hw+0.07, h+0.055, pz)
	bs.rubberTrim.AddBox(-hw, h, -hd, px, h+0.055, -hd+0.07)
}

func sktpBowlOuterCornerPt(theta, minX, minZ, px, pz float64) [3]float64 {
	ct, st := math.Cos(theta), math.Sin(theta)
	tx := math.Inf(1)
	tz := math.Inf(1)
	if ct < -1e-6 {
		tx = (minX - px) / ct
	}
	if st < -1e-6 {
		tz = (minZ - pz) / st
	}
	t := min(tx, tz)
	return [3]float64{px + t*ct, 0, pz + t*st}
}

// -----------------------------------------------------------------------------
// 6. graffiti-wall: Urban concrete street-art wall with bank curb & bollards
// -----------------------------------------------------------------------------

func sktpBuildGraffitiWall(bs *sktpBuilderSet, w, d, h float64, rng *sktpRNG) {
	hw := w * 0.5
	hd := d * 0.5
	wallThick := min(0.32, d*0.28)
	wallZ0 := -wallThick * 0.5
	wallZ1 := wallThick * 0.5

	// Ground apron slab.
	bs.concrete.AddBox(-hw, 0, -hd, hw, 0.08, hd)

	// Heavy precast concrete wall panels with vertical expansion joints.
	panelCount := 3
	gap := 0.03
	panelW := (w - float64(panelCount-1)*gap) / float64(panelCount)
	wallTop := h - 0.14
	for i := range panelCount {
		x0 := -hw + float64(i)*(panelW+gap)
		x1 := x0 + panelW
		bs.concrete.AddBox(x0, 0.08, wallZ0, x1, wallTop, wallZ1)
		if i < panelCount-1 {
			bs.rubberTrim.AddBox(x1, 0.08, wallZ0+0.02, x1+gap, wallTop, wallZ1-0.02)
		}
	}

	// Concrete coping capstone across the top.
	bs.concrete.AddBox(-hw-0.04, wallTop, wallZ0-0.05, hw+0.04, h, wallZ1+0.05)
	// Galvanized steel top drip-edge flashing.
	bs.galvSteel.AddBox(-hw-0.045, wallTop-0.02, wallZ1+0.03, hw+0.045, wallTop+0.02, wallZ1+0.055)

	// Skateable concrete quarter-bank / jersey-barrier kicker along the front (+Z) base.
	kickerH := min(0.68, h*0.24)
	bs.concrete.addBankX(-hw+0.12, hw-0.12, 0.08, kickerH, hd-0.08, wallZ1)
	bs.galvSteel.AddCylinder(
		[3]float64{-hw + 0.12, kickerH + 0.015, wallZ1 + 0.02},
		[3]float64{hw - 0.12, kickerH + 0.015, wallZ1 + 0.02},
		0.032, 0.032, 12, true, true,
	)

	// Layered bold street-art accent panels on the front (+Z) and rear (-Z) faces.
	muralY0 := kickerH + 0.18
	muralY1 := wallTop - 0.22
	muralH := muralY1 - muralY0
	// Main framed street-art backdrop panel.
	bs.artPrimary.AddBox(-hw*0.82, muralY0, wallZ1, hw*0.82, muralY1, wallZ1+0.024)
	// Diagonal / geometric stencil accent blocks (seed-varied positions).
	for i := range 4 {
		cx := -hw*0.58 + (w*0.58)*float64(i)/1.5 + rng.RangeF(-0.18, 0.18)
		cx = sktpClamp(cx, -hw*0.68, hw*0.68)
		cy := muralY0 + muralH*rng.RangeF(0.26, 0.74)
		bw := rng.RangeF(0.42, 0.86)
		bh := rng.RangeF(0.28, 0.62)
		rotZ := rng.RangeF(-0.32, 0.32)
		if i%2 == 0 {
			bs.artAccent.AddOrientedBox([3]float64{cx, cy, wallZ1 + 0.032}, [3]float64{bw, bh, 0.024}, 0, 0, rotZ)
		} else {
			bs.paintRail.AddOrientedBox([3]float64{cx, cy, wallZ1 + 0.038}, [3]float64{bw * 0.78, bh * 0.78, 0.022}, 0, 0, rotZ)
		}
	}
	// Rear mural accent panel.
	bs.artAccent.AddBox(-hw*0.65, wallTop*0.32, wallZ0-0.022, hw*0.65, wallTop*0.78, wallZ0)

	// Galvanized steel corner bollard guards with rubber bumper collars.
	for _, bx := range [2]float64{-hw + 0.16, hw - 0.16} {
		bz := hd - 0.14
		bs.galvSteel.AddCylinder([3]float64{bx, 0.08, bz}, [3]float64{bx, 0.92, bz}, 0.055, 0.055, 12, false, true)
		bs.rubberTrim.AddCylinder([3]float64{bx, 0.72, bz}, [3]float64{bx, 0.84, bz}, 0.062, 0.062, 12, true, true)
	}
}

// -----------------------------------------------------------------------------
// 7. bleacher-bench: 3-tier aluminum spectator bleacher + skateable front curb
// -----------------------------------------------------------------------------

func sktpBuildBleacherBench(bs *sktpBuilderSet, w, d, h float64, rng *sktpRNG) {
	hw := w * 0.5
	hd := d * 0.5
	tiers := 3
	seatBaseH := 0.44
	tierRise := (h - 0.42 - seatBaseH) / float64(tiers-1)
	if tierRise < 0.24 {
		tierRise = 0.24
	}
	tierRun := (d - 0.36) / float64(tiers)

	// Four galvanized steel A-frame stringer assemblies across the width.
	frameCount := 4
	for i := range frameCount {
		fx := -hw + 0.28 + (w-0.56)*float64(i)/float64(frameCount-1)
		// Rubber foot pads resting flush on y=0.
		bs.rubberTrim.AddBox(fx-0.06, 0, -hd+0.06, fx+0.06, 0.025, -hd+0.22)
		bs.rubberTrim.AddBox(fx-0.06, 0, hd-0.22, fx+0.06, 0.025, hd-0.06)
		// Bottom horizontal steel rail.
		bs.galvSteel.AddBox(fx-0.028, 0.025, -hd+0.08, fx+0.028, 0.075, hd-0.08)
		// Vertical rear post & front post.
		topSeatY := seatBaseH + float64(tiers-1)*tierRise
		bs.galvSteel.AddBox(fx-0.028, 0.075, -hd+0.10, fx+0.028, topSeatY+0.42, -hd+0.16)
		bs.galvSteel.AddBox(fx-0.028, 0.075, hd-0.16, fx+0.028, seatBaseH, hd-0.10)
		// Inclined diagonal stringer beam supporting all tiers.
		bs.galvSteel.AddBeamBetween(
			[3]float64{fx, seatBaseH - 0.04, hd - 0.14},
			[3]float64{fx, topSeatY - 0.04, -hd + 0.14},
			0.055, 0.07,
		)
		// Mid vertical support column.
		bs.galvSteel.AddBox(fx-0.024, 0.075, -0.024, fx+0.024, seatBaseH+tierRise, 0.024)
	}

	// Diagonal X-brace on the rear frame.
	topSeatY := seatBaseH + float64(tiers-1)*tierRise
	bs.galvSteel.AddBeamBetween([3]float64{-hw + 0.30, 0.12, -hd + 0.13}, [3]float64{hw - 0.30, topSeatY, -hd + 0.13}, 0.028, 0.028)
	bs.galvSteel.AddBeamBetween([3]float64{hw - 0.30, 0.12, -hd + 0.13}, [3]float64{-hw + 0.30, topSeatY, -hd + 0.13}, 0.028, 0.028)

	// Anodized aluminum seat planks and lower footboards for each tier.
	for t := range tiers {
		sy := seatBaseH + float64(t)*tierRise
		sz := hd - 0.24 - float64(t)*tierRun
		// Seat plank (double-slat aluminum profile).
		bs.aluminum.AddBox(-hw, sy-0.04, sz-0.13, hw, sy, sz+0.13)
		// Dark rubber end-caps on seat planks.
		bs.rubberTrim.AddBox(-hw-0.018, sy-0.042, sz-0.132, -hw, sy+0.002, sz+0.132)
		bs.rubberTrim.AddBox(hw, sy-0.042, sz-0.132, hw+0.018, sy+0.002, sz+0.132)
		// Footboard plank for tiers 1+.
		if t > 0 {
			fy := sy - tierRise*0.62
			fz := sz + tierRun*0.48
			bs.aluminum.AddBox(-hw+0.04, fy-0.03, fz-0.11, hw-0.04, fy, fz+0.11)
		}
	}

	// Backrest rail & painted top safety bar.
	backY := topSeatY + 0.40
	bs.paintRail.AddCylinder([3]float64{-hw, backY, -hd + 0.13}, [3]float64{hw, backY, -hd + 0.13}, 0.026, 0.026, 10, true, true)
	bs.aluminum.AddBox(-hw, topSeatY+0.18, -hd+0.11, hw, topSeatY+0.30, -hd+0.15)

	// Low skateable concrete curb along the front apron (+Z) with galvanized coping.
	curbY := 0.24 + rng.RangeF(-0.02, 0.02)
	bs.concrete.AddBox(-hw+0.12, 0, hd-0.06, hw-0.12, curbY, hd+0.16)
	bs.galvSteel.AddBox(-hw+0.12, curbY-0.03, hd+0.13, hw-0.12, curbY+0.012, hd+0.17)
}

// -----------------------------------------------------------------------------
// 8. skate-plaza: Full assembled urban skatepark plaza combining multiple props
// -----------------------------------------------------------------------------

func sktpBuildSkatePlaza(bs *sktpBuilderSet, w, d, h float64, rng *sktpRNG) {
	hw := w * 0.5
	hd := d * 0.5
	slabH := 0.14

	// Troweled concrete plaza deck with dark rubber perimeter expansion curbs.
	bs.concrete.AddBox(-hw, 0, -hd, hw, slabH, hd)
	bs.rubberTrim.AddBox(-hw, slabH, -hd, hw, slabH+0.05, -hd+0.10)
	bs.rubberTrim.AddBox(-hw, slabH, hd-0.10, hw, slabH+0.05, hd)
	bs.rubberTrim.AddBox(-hw, slabH, -hd+0.10, -hw+0.10, slabH+0.05, hd-0.10)
	bs.rubberTrim.AddBox(hw-0.10, slabH, -hd+0.10, hw, slabH+0.05, hd-0.10)

	// Subtle expansion joint grid lines across the plaza concrete.
	bs.rubberTrim.AddBox(-hw+0.12, slabH-0.002, -0.02, hw-0.12, slabH+0.006, 0.02)
	bs.rubberTrim.AddBox(-0.02, slabH-0.002, -hd+0.12, 0.02, slabH+0.006, hd-0.12)

	// 1. Centerpiece funbox-ledge in the middle of the plaza.
	var funbox sktpBuilderSet
	sktpBuildFunboxLedge(&funbox, 4.2, 5.8, 1.05, rng)
	sktpAppendSet(bs, &funbox, [3]float64{0, slabH, 0.4}, 0, 0, 0, 1.0)

	// 2. Curved bowl-corner anchor in the rear-left (-X, -Z) quadrant.
	var bowl sktpBuilderSet
	sktpBuildBowlCorner(&bowl, 4.6, 4.6, 1.75, rng)
	sktpAppendSet(bs, &bowl, [3]float64{-hw + 2.6, slabH, -hd + 2.6}, 0, 0, 0, 1.0)

	// 3. Quarter-ramp facing inward on the right (+X) flank.
	var qRamp sktpBuilderSet
	sktpBuildQuarterRamp(&qRamp, 3.8, 3.0, 1.65, rng)
	sktpAppendSet(bs, &qRamp, [3]float64{hw - 1.85, slabH, -0.4}, 0, math.Pi*0.5, 0, 1.0)

	// 4. Street grind-rail in the front-left lane.
	var rail sktpBuilderSet
	sktpBuildGrindRail(&rail, 0.72, 3.8, 0.48, rng)
	railYaw := rng.RangeF(-0.14, 0.14)
	sktpAppendSet(bs, &rail, [3]float64{-hw * 0.46, slabH, hd * 0.44}, 0, railYaw, 0, 1.0)

	// 5. Graffiti street-art backdrop wall along the rear-right edge.
	var wall sktpBuilderSet
	sktpBuildGraffitiWall(&wall, 5.2, 1.25, h-slabH, rng)
	sktpAppendSet(bs, &wall, [3]float64{hw * 0.34, slabH, -hd + 0.95}, 0, 0, 0, 1.0)

	// 6. Spectator bleacher-bench along the front-right sideline.
	var bleacher sktpBuilderSet
	sktpBuildBleacherBench(&bleacher, 4.0, 1.95, 1.42, rng)
	sktpAppendSet(bs, &bleacher, [3]float64{hw * 0.42, slabH, hd - 1.35}, 0, math.Pi, 0, 1.0)
}
