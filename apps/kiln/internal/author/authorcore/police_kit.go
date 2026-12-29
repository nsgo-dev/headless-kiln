package authorcore

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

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

// PoliceKind identifies one of the procedural police precinct, detective office,
// and evidence room prop presets built by BuildPoliceKit.
type PoliceKind string

// Supported procedural police precinct prop kinds.
const (
	PoliceDetectiveDesk   PoliceKind = "detective-desk"
	PoliceEvidenceBoard   PoliceKind = "evidence-board"
	PoliceMugshotWall     PoliceKind = "mugshot-wall"
	PoliceHoldingBench    PoliceKind = "holding-bench"
	PoliceDispatchRadio   PoliceKind = "dispatch-radio"
	PoliceLockerEvidence  PoliceKind = "locker-evidence"
	PoliceBarricadeHorse  PoliceKind = "barricade-horse"
	PolicePrecinctBullpen PoliceKind = "precinct-bullpen"
)

// Defaults for procedural police prop generation.
const (
	DefaultPoliceKind = PoliceDetectiveDesk
	DefaultPoliceSeed = int64(1)
)

// PoliceKinds returns all 8 supported police precinct prop kinds in canonical order.
func PoliceKinds() []string {
	return []string{
		string(PoliceDetectiveDesk),
		string(PoliceEvidenceBoard),
		string(PoliceMugshotWall),
		string(PoliceHoldingBench),
		string(PoliceDispatchRadio),
		string(PoliceLockerEvidence),
		string(PoliceBarricadeHorse),
		string(PolicePrecinctBullpen),
	}
}

// PoliceOptions configures procedural police precinct prop generation.
// Zero Width, Depth, or Height uses the preset's natural real-world dimensions.
type PoliceOptions struct {
	Kind   PoliceKind `json:"kind,omitempty"`
	Width  float64    `json:"width,omitempty"`
	Depth  float64    `json:"depth,omitempty"`
	Height float64    `json:"height,omitempty"`
	Seed   int64      `json:"seed,omitempty"`
}

// PoliceReport summarizes a generated procedural police prop asset.
type PoliceReport struct {
	Kind        PoliceKind     `json:"kind"`
	Width       float64        `json:"width"`
	Depth       float64        `json:"depth"`
	Height      float64        `json:"height"`
	Seed        int64          `json:"seed"`
	Meshes      int            `json:"meshes"`
	Vertices    int            `json:"vertices"`
	Triangles   int            `json:"triangles"`
	Materials   []string       `json:"materials"`
	Bounds      scenecore4.Box `json:"bounds"`
	HasUVs      bool           `json:"hasUVs"`
	HasTangents bool           `json:"hasTangents"`
}

type polcDims struct {
	width  float64
	depth  float64
	height float64
}

func polcDefaultDims(kind PoliceKind) (polcDims, bool) {
	switch kind {
	case PoliceDetectiveDesk:
		return polcDims{width: 1.56, depth: 0.82, height: 1.18}, true
	case PoliceEvidenceBoard:
		return polcDims{width: 1.84, depth: 0.68, height: 1.92}, true
	case PoliceMugshotWall:
		return polcDims{width: 2.20, depth: 1.35, height: 2.35}, true
	case PoliceHoldingBench:
		return polcDims{width: 1.85, depth: 0.62, height: 0.88}, true
	case PoliceDispatchRadio:
		return polcDims{width: 0.96, depth: 0.46, height: 0.68}, true
	case PoliceLockerEvidence:
		return polcDims{width: 1.32, depth: 0.56, height: 2.08}, true
	case PoliceBarricadeHorse:
		return polcDims{width: 2.10, depth: 0.84, height: 1.16}, true
	case PolicePrecinctBullpen:
		return polcDims{width: 6.80, depth: 5.40, height: 2.55}, true
	default:
		return polcDims{}, false
	}
}

type polcResolvedOpts struct {
	kind    PoliceKind
	width   float64
	depth   float64
	height  float64
	defDims polcDims
	seed    int64
}

func polcIsPosFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

func polcResolveOptions(opts PoliceOptions) (polcResolvedOpts, error) {
	kind := PoliceKind(strings.ToLower(strings.TrimSpace(string(opts.Kind))))
	if kind == "" {
		kind = DefaultPoliceKind
	}
	defs, ok := polcDefaultDims(kind)
	if !ok {
		return polcResolvedOpts{}, fmt.Errorf("author: unsupported police prop kind %q (want one of: %s)", opts.Kind, strings.Join(PoliceKinds(), ", "))
	}

	w := opts.Width
	if w == 0 {
		w = defs.width
	} else if !polcIsPosFinite(w) {
		return polcResolvedOpts{}, fmt.Errorf("author: police prop width must be positive, got %v", opts.Width)
	}

	d := opts.Depth
	if d == 0 {
		d = defs.depth
	} else if !polcIsPosFinite(d) {
		return polcResolvedOpts{}, fmt.Errorf("author: police prop depth must be positive, got %v", opts.Depth)
	}

	h := opts.Height
	if h == 0 {
		h = defs.height
	} else if !polcIsPosFinite(h) {
		return polcResolvedOpts{}, fmt.Errorf("author: police prop height must be positive, got %v", opts.Height)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultPoliceSeed
	}

	return polcResolvedOpts{
		kind:    kind,
		width:   w,
		depth:   d,
		height:  h,
		defDims: defs,
		seed:    seed,
	}, nil
}

// polcRNG is a deterministic xorshift64* PRNG for police prop variation.
type polcRNG struct {
	state uint64
}

func polcNewRNG(seed int64) *polcRNG {
	s := uint64(seed) ^ 0x504f4c4943453031
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	r := &polcRNG{state: s}
	r.NextU64()
	r.NextU64()
	return r
}

func (r *polcRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *polcRNG) Unit() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *polcRNG) RangeF(lo, hi float64) float64 {
	return lo + r.Unit()*(hi-lo)
}

// polcMeshBuilder accumulates indexed triangles for a single PBR material slot.
type polcMeshBuilder struct {
	pos []math3d.Vec3
	nrm []math3d.Vec3
	uv  []math3d.Vec2
	idx []uint32
}

type polcBuilderSet struct {
	steelGray     polcMeshBuilder
	darkIron      polcMeshBuilder
	chromeBrass   polcMeshBuilder
	scratchedOak  polcMeshBuilder
	corkboard     polcMeshBuilder
	pinnedPaper   polcMeshBuilder
	redString     polcMeshBuilder
	darkRubber    polcMeshBuilder
	cautionYellow polcMeshBuilder
	amberLED      polcMeshBuilder
	blueLED       polcMeshBuilder
}

func (bs *polcBuilderSet) AllBuilders() []*polcMeshBuilder {
	return []*polcMeshBuilder{
		&bs.steelGray,
		&bs.darkIron,
		&bs.chromeBrass,
		&bs.scratchedOak,
		&bs.corkboard,
		&bs.pinnedPaper,
		&bs.redString,
		&bs.darkRubber,
		&bs.cautionYellow,
		&bs.amberLED,
		&bs.blueLED,
	}
}

func polcVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func polcVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func polcVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func polcVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func polcVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func polcVecNorm(a [3]float64) [3]float64 {
	l := polcVecLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func polcToVec3(v [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])}
}

func polcRotEuler(p [3]float64, rx, ry, rz float64) [3]float64 {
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

func polcPlanarUV(p, n [3]float64, scale float64) math3d.Vec2 {
	ax, ay, az := math.Abs(n[0]), math.Abs(n[1]), math.Abs(n[2])
	if ay >= ax && ay >= az {
		return math3d.Vec2{X: float32(p[0] * scale), Y: float32(p[2] * scale)}
	}
	if ax >= az {
		return math3d.Vec2{X: float32(p[2] * scale), Y: float32(p[1] * scale)}
	}
	return math3d.Vec2{X: float32(p[0] * scale), Y: float32(p[1] * scale)}
}

func (b *polcMeshBuilder) AddQuad(a, c, d, e [3]float64, uvScale float64) {
	ab := polcVecSub(c, a)
	ad := polcVecSub(e, a)
	cr := polcVecCross(ab, ad)
	if polcVecLen(cr) < 1e-12 {
		cr = polcVecCross(polcVecSub(d, c), polcVecSub(e, c))
		if polcVecLen(cr) < 1e-12 {
			return
		}
	}
	n := polcVecNorm(cr)
	base := uint32(len(b.pos))
	nv := polcToVec3(n)
	b.pos = append(b.pos, polcToVec3(a), polcToVec3(c), polcToVec3(d), polcToVec3(e))
	b.nrm = append(b.nrm, nv, nv, nv, nv)
	b.uv = append(b.uv,
		polcPlanarUV(a, n, uvScale),
		polcPlanarUV(c, n, uvScale),
		polcPlanarUV(d, n, uvScale),
		polcPlanarUV(e, n, uvScale),
	)
	b.idx = append(b.idx, base, base+1, base+2, base, base+2, base+3)
}

func (b *polcMeshBuilder) AddBox(x0, y0, z0, x1, y1, z1 float64) {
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

func (b *polcMeshBuilder) AddOrientedBox(center, size [3]float64, rx, ry, rz float64) {
	hx, hy, hz := size[0]*0.5, size[1]*0.5, size[2]*0.5
	if hx < 1e-6 || hy < 1e-6 || hz < 1e-6 {
		return
	}
	pt := func(lx, ly, lz float64) [3]float64 {
		return polcVecAdd(center, polcRotEuler([3]float64{lx, ly, lz}, rx, ry, rz))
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

func (b *polcMeshBuilder) AddBeamBetween(a, c [3]float64, w, h float64) {
	dir := polcVecSub(c, a)
	length := polcVecLen(dir)
	if length < 1e-6 || w < 1e-6 || h < 1e-6 {
		return
	}
	fwd := polcVecNorm(dir)
	up := [3]float64{0, 1, 0}
	if math.Abs(fwd[1]) > 0.95 {
		up = [3]float64{1, 0, 0}
	}
	right := polcVecNorm(polcVecCross(up, fwd))
	trueUp := polcVecCross(fwd, right)

	hw := w * 0.5
	hh := h * 0.5
	off := func(base [3]float64, sr, su float64) [3]float64 {
		return polcVecAdd(base, polcVecAdd(polcVecScale(right, sr), polcVecScale(trueUp, su)))
	}
	a00 := off(a, -hw, -hh)
	a10 := off(a, hw, -hh)
	a11 := off(a, hw, hh)
	a01 := off(a, -hw, hh)
	c00 := off(c, -hw, -hh)
	c10 := off(c, hw, -hh)
	c11 := off(c, hw, hh)
	c01 := off(c, -hw, hh)

	b.AddQuad(a00, a10, c10, c00, 1.0)
	b.AddQuad(a10, a11, c11, c10, 1.0)
	b.AddQuad(a11, a01, c01, c11, 1.0)
	b.AddQuad(a01, a00, c00, c01, 1.0)
	b.AddQuad(a01, a11, a10, a00, 1.0)
	b.AddQuad(c00, c10, c11, c01, 1.0)
}

func (b *polcMeshBuilder) AddCylinderY(cx, y0, y1, cz, rBot, rTop float64, segs int) {
	if y1 < y0 {
		y0, y1 = y1, y0
		rBot, rTop = rTop, rBot
	}
	if y1-y0 < 1e-6 || (rBot < 1e-6 && rTop < 1e-6) {
		return
	}
	if segs < 6 {
		segs = 6
	}
	for i := 0; i < segs; i++ {
		t0 := 2.0 * math.Pi * float64(i) / float64(segs)
		t1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(t0), math.Sin(t0)
		c1, s1 := math.Cos(t1), math.Sin(t1)

		b0 := [3]float64{cx + rBot*c0, y0, cz + rBot*s0}
		b1 := [3]float64{cx + rBot*c1, y0, cz + rBot*s1}
		u0 := [3]float64{cx + rTop*c0, y1, cz + rTop*s0}
		u1 := [3]float64{cx + rTop*c1, y1, cz + rTop*s1}
		b.AddQuad(b0, b1, u1, u0, 1.0)

		if rTop > 1e-6 {
			topC := [3]float64{cx, y1, cz}
			b.AddQuad(topC, u0, u1, topC, 1.0)
		}
		if rBot > 1e-6 {
			botC := [3]float64{cx, y0, cz}
			b.AddQuad(botC, b1, b0, botC, 1.0)
		}
	}
}

func (b *polcMeshBuilder) AddCylinderZ(cx, cy, z0, z1, r float64, segs int) {
	if z1 < z0 {
		z0, z1 = z1, z0
	}
	if z1-z0 < 1e-6 || r < 1e-6 {
		return
	}
	if segs < 6 {
		segs = 6
	}
	for i := 0; i < segs; i++ {
		t0 := 2.0 * math.Pi * float64(i) / float64(segs)
		t1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(t0), math.Sin(t0)
		c1, s1 := math.Cos(t1), math.Sin(t1)

		p0 := [3]float64{cx + r*c0, cy + r*s0, z0}
		p1 := [3]float64{cx + r*c1, cy + r*s1, z0}
		q0 := [3]float64{cx + r*c0, cy + r*s0, z1}
		q1 := [3]float64{cx + r*c1, cy + r*s1, z1}
		b.AddQuad(p1, p0, q0, q1, 1.0)

		fC := [3]float64{cx, cy, z1}
		b.AddQuad(fC, q0, q1, fC, 1.0)
		bC := [3]float64{cx, cy, z0}
		b.AddQuad(bC, p1, p0, bC, 1.0)
	}
}

func (b *polcMeshBuilder) AddCylinderX(x0, x1, cy, cz, r float64, segs int) {
	if x1 < x0 {
		x0, x1 = x1, x0
	}
	if x1-x0 < 1e-6 || r < 1e-6 {
		return
	}
	if segs < 6 {
		segs = 6
	}
	for i := 0; i < segs; i++ {
		t0 := 2.0 * math.Pi * float64(i) / float64(segs)
		t1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(t0), math.Sin(t0)
		c1, s1 := math.Cos(t1), math.Sin(t1)

		p0 := [3]float64{x0, cy + r*c0, cz + r*s0}
		p1 := [3]float64{x0, cy + r*c1, cz + r*s1}
		q0 := [3]float64{x1, cy + r*c0, cz + r*s0}
		q1 := [3]float64{x1, cy + r*c1, cz + r*s1}
		b.AddQuad(p0, p1, q1, q0, 1.0)

		rC := [3]float64{x1, cy, cz}
		b.AddQuad(rC, q0, q1, rC, 1.0)
		lC := [3]float64{x0, cy, cz}
		b.AddQuad(lC, p1, p0, lC, 1.0)
	}
}

func (b *polcMeshBuilder) ScaleShift(sx, sy, sz, dy float64) {
	if len(b.pos) == 0 {
		return
	}
	invSX := 1.0 / sx
	invSY := 1.0 / sy
	invSZ := 1.0 / sz
	for i := range b.pos {
		p := b.pos[i]
		b.pos[i] = math3d.Vec3{
			X: float32(float64(p.X) * sx),
			Y: float32(float64(p.Y)*sy + dy),
			Z: float32(float64(p.Z) * sz),
		}
		n := b.nrm[i]
		nn := polcVecNorm([3]float64{
			float64(n.X) * invSX,
			float64(n.Y) * invSY,
			float64(n.Z) * invSZ,
		})
		b.nrm[i] = polcToVec3(nn)
	}
}

func polcSetBoundsY(bs *polcBuilderSet) (float64, float64) {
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

func polcAppendBuilder(dst, src *polcMeshBuilder, offset [3]float64, rx, ry, rz, scale float64) {
	if len(src.pos) == 0 {
		return
	}
	base := uint32(len(dst.pos))
	for i := range src.pos {
		p := [3]float64{float64(src.pos[i].X) * scale, float64(src.pos[i].Y) * scale, float64(src.pos[i].Z) * scale}
		rp := polcVecAdd(offset, polcRotEuler(p, rx, ry, rz))
		n := [3]float64{float64(src.nrm[i].X), float64(src.nrm[i].Y), float64(src.nrm[i].Z)}
		rn := polcVecNorm(polcRotEuler(n, rx, ry, rz))
		dst.pos = append(dst.pos, polcToVec3(rp))
		dst.nrm = append(dst.nrm, polcToVec3(rn))
		dst.uv = append(dst.uv, src.uv[i])
	}
	for _, ix := range src.idx {
		dst.idx = append(dst.idx, base+ix)
	}
}

func polcAppendSet(dst, src *polcBuilderSet, offset [3]float64, rx, ry, rz, scale float64) {
	db := dst.AllBuilders()
	sb := src.AllBuilders()
	for i := range db {
		polcAppendBuilder(db[i], sb[i], offset, rx, ry, rz, scale)
	}
}

// BuildPoliceKit generates a procedural police precinct, detective office, or
// evidence room prop asset grounded flush at y = 0 with deterministic geometry,
// outward unit normals, UVs, tangents, and realistic PBR materials.
func BuildPoliceKit(opts PoliceOptions) (*scenemodel.Built, PoliceReport, error) {
	norm, err := polcResolveOptions(opts)
	if err != nil {
		return nil, PoliceReport{}, err
	}

	rng := polcNewRNG(norm.seed)
	var bs polcBuilderSet

	switch norm.kind {
	case PoliceDetectiveDesk:
		polcBuildDetectiveDesk(&bs, norm.defDims.width, norm.defDims.depth, norm.defDims.height, rng)
	case PoliceEvidenceBoard:
		polcBuildEvidenceBoard(&bs, norm.defDims.width, norm.defDims.depth, norm.defDims.height, rng)
	case PoliceMugshotWall:
		polcBuildMugshotWall(&bs, norm.defDims.width, norm.defDims.depth, norm.defDims.height, rng)
	case PoliceHoldingBench:
		polcBuildHoldingBench(&bs, norm.defDims.width, norm.defDims.depth, norm.defDims.height, rng)
	case PoliceDispatchRadio:
		polcBuildDispatchRadio(&bs, norm.defDims.width, norm.defDims.depth, norm.defDims.height, rng)
	case PoliceLockerEvidence:
		polcBuildLockerEvidence(&bs, norm.defDims.width, norm.defDims.depth, norm.defDims.height, rng)
	case PoliceBarricadeHorse:
		polcBuildBarricadeHorse(&bs, norm.defDims.width, norm.defDims.depth, norm.defDims.height, rng)
	case PolicePrecinctBullpen:
		polcBuildPrecinctBullpen(&bs, norm.defDims.width, norm.defDims.depth, norm.defDims.height, rng)
	}

	sx := norm.width / norm.defDims.width
	sy := norm.height / norm.defDims.height
	sz := norm.depth / norm.defDims.depth

	minY, _ := polcSetBoundsY(&bs)
	dy := 0.0
	if !math.IsInf(minY, 0) {
		dy = -minY * sy
	}
	for _, b := range bs.AllBuilders() {
		b.ScaleShift(sx, sy, sz, dy)
	}

	type polcSlot struct {
		name      string
		builder   *polcMeshBuilder
		color     math3d.Vec4
		roughness float32
		metallic  float32
		emissive  math3d.Vec3
	}

	slots := []polcSlot{
		{
			name:      "steel_gray",
			builder:   &bs.steelGray,
			color:     math3d.Vec4{X: 0.38, Y: 0.41, Z: 0.45, W: 1.0},
			roughness: 0.38,
			metallic:  0.78,
		},
		{
			name:      "dark_iron",
			builder:   &bs.darkIron,
			color:     math3d.Vec4{X: 0.16, Y: 0.18, Z: 0.21, W: 1.0},
			roughness: 0.32,
			metallic:  0.86,
		},
		{
			name:      "chrome_brass",
			builder:   &bs.chromeBrass,
			color:     math3d.Vec4{X: 0.74, Y: 0.66, Z: 0.44, W: 1.0},
			roughness: 0.24,
			metallic:  0.90,
		},
		{
			name:      "scratched_oak",
			builder:   &bs.scratchedOak,
			color:     math3d.Vec4{X: 0.44, Y: 0.30, Z: 0.18, W: 1.0},
			roughness: 0.68,
			metallic:  0.00,
		},
		{
			name:      "corkboard",
			builder:   &bs.corkboard,
			color:     math3d.Vec4{X: 0.66, Y: 0.49, Z: 0.31, W: 1.0},
			roughness: 0.90,
			metallic:  0.00,
		},
		{
			name:      "pinned_paper",
			builder:   &bs.pinnedPaper,
			color:     math3d.Vec4{X: 0.86, Y: 0.82, Z: 0.72, W: 1.0},
			roughness: 0.84,
			metallic:  0.00,
		},
		{
			name:      "red_string",
			builder:   &bs.redString,
			color:     math3d.Vec4{X: 0.74, Y: 0.14, Z: 0.14, W: 1.0},
			roughness: 0.76,
			metallic:  0.00,
		},
		{
			name:      "dark_rubber",
			builder:   &bs.darkRubber,
			color:     math3d.Vec4{X: 0.10, Y: 0.11, Z: 0.12, W: 1.0},
			roughness: 0.86,
			metallic:  0.02,
		},
		{
			name:      "caution_yellow",
			builder:   &bs.cautionYellow,
			color:     math3d.Vec4{X: 0.92, Y: 0.72, Z: 0.10, W: 1.0},
			roughness: 0.42,
			metallic:  0.05,
		},
		{
			name:      "amber_led",
			builder:   &bs.amberLED,
			color:     math3d.Vec4{X: 1.00, Y: 0.64, Z: 0.12, W: 1.0},
			roughness: 0.16,
			metallic:  0.04,
			emissive:  math3d.Vec3{X: 3.20, Y: 1.90, Z: 0.30},
		},
		{
			name:      "blue_led",
			builder:   &bs.blueLED,
			color:     math3d.Vec4{X: 0.16, Y: 0.56, Z: 1.00, W: 1.0},
			roughness: 0.16,
			metallic:  0.04,
			emissive:  math3d.Vec3{X: 0.40, Y: 1.80, Z: 3.80},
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
		if err := GenerateGLTFAwareTangents(&mesh); err != nil {
			return nil, PoliceReport{}, fmt.Errorf("author: police %s %s tangents: %w", norm.kind, sl.name, err)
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
		usedMats = append(usedMats, sl.name)
		totalVerts += len(mesh.Positions)
		totalTris += len(mesh.Indices) / 3
		nextID++
	}

	if len(parts) == 0 {
		return nil, PoliceReport{}, fmt.Errorf("author: police prop %q produced no geometry", norm.kind)
	}

	nodeName := "police_" + strings.ReplaceAll(string(norm.kind), "-", "_")
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, PoliceReport{}, err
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

	report := PoliceReport{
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

// WritePoliceGLB builds a procedural police prop and writes its binary glTF
// (.glb) representation to outPath, creating parent directories as needed.
func WritePoliceGLB(outPath string, opts PoliceOptions) (PoliceReport, int, error) {
	built, report, err := BuildPoliceKit(opts)
	if err != nil {
		return PoliceReport{}, 0, err
	}
	glbBytes, glbReport, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return PoliceReport{}, 0, err
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return PoliceReport{}, 0, err
	}
	if err := mediaexr.WriteFile(outPath, glbBytes); err != nil {
		return PoliceReport{}, 0, err
	}
	report.Meshes = glbReport.Meshes
	return report, len(glbBytes), nil
}

// -----------------------------------------------------------------------------
// Prop 1: detective-desk — Double-pedestal precinct detective desk with lamp,
// monitor, telephone, case folders, and wire inbox tray.
// -----------------------------------------------------------------------------

func polcBuildDetectiveDesk(bs *polcBuilderSet, w, d, h float64, rng *polcRNG) {
	hw := w * 0.5
	hd := d * 0.5
	deskTopY := 0.76
	topThick := 0.042

	// Scratched oak desktop slab with dark rubber edge trim.
	bs.scratchedOak.AddBox(-hw, deskTopY-topThick, -hd, hw, deskTopY, hd)
	bs.darkRubber.AddBox(-hw-0.008, deskTopY-topThick+0.004, -hd-0.008, hw+0.008, deskTopY-0.004, -hd+0.004)
	bs.darkRubber.AddBox(-hw-0.008, deskTopY-topThick+0.004, hd-0.004, hw+0.008, deskTopY-0.004, hd+0.008)

	// Left and right steel drawer pedestals resting on rubber leveling feet.
	pedW := w * 0.27
	pedZ0 := -hd + 0.04
	pedZ1 := hd - 0.05
	footH := 0.035

	for _, side := range []float64{-1, 1} {
		px0 := side*(hw-0.03-pedW) - (1-side)*0.0
		px1 := side * (hw - 0.03)
		if px0 > px1 {
			px0, px1 = px1, px0
		}
		// Pedestal steel carcass.
		bs.steelGray.AddBox(px0, footH, pedZ0, px1, deskTopY-topThick, pedZ1)
		// Four dark rubber feet under each pedestal.
		for _, fx := range []float64{px0 + 0.035, px1 - 0.035} {
			for _, fz := range []float64{pedZ0 + 0.04, pedZ1 - 0.04} {
				bs.darkRubber.AddCylinderY(fx, 0, footH, fz, 0.022, 0.025, 10)
			}
		}

		// Three front drawer faces with chrome/brass pull handles and label frames.
		drawH := (deskTopY - topThick - footH - 0.04) / 3.0
		for di := 0; di < 3; di++ {
			dy0 := footH + 0.02 + float64(di)*drawH
			dy1 := dy0 + drawH - 0.012
			bs.steelGray.AddBox(px0+0.014, dy0, pedZ1, px1-0.014, dy1, pedZ1+0.018)
			cx := 0.5 * (px0 + px1)
			cy := 0.5 * (dy0 + dy1)
			// Pull handle bar + standoffs.
			bs.chromeBrass.AddBox(cx-0.065, cy-0.008, pedZ1+0.032, cx+0.065, cy+0.008, pedZ1+0.044)
			bs.darkIron.AddBox(cx-0.058, cy-0.008, pedZ1+0.018, cx-0.046, cy+0.008, pedZ1+0.034)
			bs.darkIron.AddBox(cx+0.046, cy-0.008, pedZ1+0.018, cx+0.058, cy+0.008, pedZ1+0.034)
			// Label card slot.
			bs.pinnedPaper.AddBox(cx-0.032, dy1-0.038, pedZ1+0.018, cx+0.032, dy1-0.014, pedZ1+0.022)
		}
	}

	// Center knee-well modesty panel and pencil drawer.
	wellX0 := -hw + 0.03 + pedW
	wellX1 := hw - 0.03 - pedW
	bs.steelGray.AddBox(wellX0, 0.24, pedZ0, wellX1, deskTopY-topThick, pedZ0+0.022)
	bs.steelGray.AddBox(wellX0+0.02, deskTopY-topThick-0.085, pedZ0+0.04, wellX1-0.02, deskTopY-topThick, pedZ1)
	bs.chromeBrass.AddBox(-0.055, deskTopY-topThick-0.050, pedZ1, 0.055, deskTopY-topThick-0.036, pedZ1+0.020)

	// Classic precinct banker's desk lamp (left rear corner).
	lampX := -hw + 0.22 + rng.RangeF(-0.03, 0.03)
	lampZ := -hd + 0.18 + rng.RangeF(-0.02, 0.02)
	bs.chromeBrass.AddCylinderY(lampX, deskTopY, deskTopY+0.026, lampZ, 0.075, 0.065, 14)
	bs.chromeBrass.AddCylinderY(lampX, deskTopY+0.026, deskTopY+0.30, lampZ, 0.012, 0.010, 10)
	bs.chromeBrass.AddBeamBetween(
		[3]float64{lampX, deskTopY + 0.29, lampZ},
		[3]float64{lampX + 0.06, deskTopY + 0.36, lampZ + 0.05},
		0.014, 0.014,
	)
	// Angled lamp shade with glowing amber underside.
	shadeC := [3]float64{lampX + 0.08, deskTopY + 0.35, lampZ + 0.06}
	bs.darkIron.AddOrientedBox(shadeC, [3]float64{0.20, 0.065, 0.11}, 0.25, -0.35, 0)
	bs.amberLED.AddOrientedBox(
		polcVecAdd(shadeC, [3]float64{0, -0.028, 0.008}),
		[3]float64{0.17, 0.016, 0.085},
		0.25, -0.35, 0,
	)

	// Desktop precinct computer monitor & keyboard (center-rear).
	monX := 0.04 + rng.RangeF(-0.04, 0.04)
	monZ := -hd + 0.20
	monH := h - deskTopY
	if monH < 0.34 {
		monH = 0.34
	}
	bs.darkIron.AddBox(monX-0.11, deskTopY, monZ-0.07, monX+0.11, deskTopY+0.018, monZ+0.07)
	bs.darkIron.AddBox(monX-0.03, deskTopY+0.018, monZ-0.025, monX+0.03, deskTopY+0.11, monZ+0.025)
	// Monitor bezel + glowing blue terminal screen.
	bs.steelGray.AddBox(monX-0.23, deskTopY+0.10, monZ-0.055, monX+0.23, deskTopY+monH, monZ+0.025)
	bs.blueLED.AddBox(monX-0.205, deskTopY+0.125, monZ+0.024, monX+0.205, deskTopY+monH-0.025, monZ+0.030)
	// Status LED dot on bezel.
	bs.amberLED.AddBox(monX+0.16, deskTopY+0.108, monZ+0.025, monX+0.18, deskTopY+0.116, monZ+0.032)
	// Keyboard + mouse pad.
	bs.darkRubber.AddOrientedBox([3]float64{monX, deskTopY + 0.014, monZ + 0.24}, [3]float64{0.38, 0.022, 0.13}, 0.09, 0, 0)
	bs.darkRubber.AddBox(monX+0.23, deskTopY, monZ+0.18, monX+0.36, deskTopY+0.005, monZ+0.31)
	bs.steelGray.AddBox(monX+0.27, deskTopY+0.005, monZ+0.22, monX+0.32, deskTopY+0.026, monZ+0.28)

	// Precinct desk telephone (right-rear).
	telX := hw - 0.24
	telZ := -hd + 0.22
	bs.darkRubber.AddOrientedBox([3]float64{telX, deskTopY + 0.042, telZ}, [3]float64{0.18, 0.075, 0.19}, 0.16, -0.22, 0)
	bs.darkIron.AddOrientedBox([3]float64{telX - 0.055, deskTopY + 0.092, telZ}, [3]float64{0.05, 0.035, 0.21}, 0.16, -0.22, 0)
	bs.blueLED.AddBox(telX+0.01, deskTopY+0.068, telZ-0.03, telX+0.06, deskTopY+0.082, telZ+0.02)

	// Stacked manila case files + red confidential folder (right front).
	fileX := hw - 0.26
	fileZ := hd - 0.24
	for i := 0; i < 4; i++ {
		yaw := rng.RangeF(-0.18, 0.18)
		fy := deskTopY + 0.009 + float64(i)*0.018
		if i == 3 {
			bs.redString.AddOrientedBox([3]float64{fileX, fy, fileZ}, [3]float64{0.25, 0.016, 0.32}, 0, yaw, 0)
		} else {
			bs.pinnedPaper.AddOrientedBox([3]float64{fileX, fy, fileZ}, [3]float64{0.26, 0.016, 0.33}, 0, yaw, 0)
		}
	}

	// Wire inbox tray (left front) with papers and coffee mug.
	trayX := -hw + 0.25
	trayZ := hd - 0.24
	bs.darkIron.AddBox(trayX-0.14, deskTopY, trayZ-0.17, trayX+0.14, deskTopY+0.008, trayZ+0.17)
	bs.darkIron.AddBox(trayX-0.14, deskTopY, trayZ-0.17, trayX-0.132, deskTopY+0.065, trayZ+0.17)
	bs.darkIron.AddBox(trayX+0.132, deskTopY, trayZ-0.17, trayX+0.14, deskTopY+0.065, trayZ+0.17)
	bs.darkIron.AddBox(trayX-0.14, deskTopY, trayZ-0.17, trayX+0.14, deskTopY+0.065, trayZ-0.162)
	bs.pinnedPaper.AddBox(trayX-0.12, deskTopY+0.008, trayZ-0.14, trayX+0.12, deskTopY+0.042, trayZ+0.14)

	// Detective coffee mug.
	mugX := -hw + 0.50 + rng.RangeF(-0.04, 0.04)
	mugZ := hd - 0.17
	bs.pinnedPaper.AddCylinderY(mugX, deskTopY, deskTopY+0.095, mugZ, 0.040, 0.042, 12)
	bs.darkRubber.AddCylinderY(mugX, deskTopY+0.088, deskTopY+0.096, mugZ, 0.034, 0.034, 12)
}

// -----------------------------------------------------------------------------
// Prop 2: evidence-board — Freestanding rolling detective corkboard with oak
// frame, pinned case photos/notes, push-pins, and crisscrossing red yarn.
// -----------------------------------------------------------------------------

func polcBuildEvidenceBoard(bs *polcBuilderSet, w, d, h float64, rng *polcRNG) {
	hw := w * 0.5
	hd := d * 0.5

	// Rolling steel base feet + caster wheels.
	wheelR := 0.042
	barY := wheelR * 2.0
	for _, sx := range []float64{-1, 1} {
		lx := sx * (hw - 0.08)
		bs.darkIron.AddBox(lx-0.028, barY, -hd, lx+0.028, barY+0.045, hd)
		for _, sz := range []float64{-1, 1} {
			wz := sz * (hd - 0.06)
			bs.darkRubber.AddCylinderX(lx-0.020, lx+0.020, wheelR, wz, wheelR, 12)
			bs.chromeBrass.AddBox(lx-0.024, wheelR, wz-0.015, lx+0.024, barY+0.005, wz+0.015)
		}
		// Vertical steel upright post.
		bs.steelGray.AddBox(lx-0.024, barY+0.045, -0.026, lx+0.024, h-0.08, 0.026)
		// Diagonal gusset braces to base bar.
		bs.darkIron.AddBeamBetween([3]float64{lx, barY + 0.04, -hd + 0.08}, [3]float64{lx, barY + 0.36, -0.02}, 0.024, 0.024)
		bs.darkIron.AddBeamBetween([3]float64{lx, barY + 0.04, hd - 0.08}, [3]float64{lx, barY + 0.36, 0.02}, 0.024, 0.024)
	}
	// Lower crossbar between legs.
	bs.steelGray.AddBox(-hw+0.08, barY+0.14, -0.020, hw-0.08, barY+0.18, 0.020)

	// Main corkboard panel + oak surround frame.
	boardY0 := h * 0.34
	boardY1 := h - 0.04
	boardX0 := -hw + 0.11
	boardX1 := hw - 0.11
	frameT := 0.045
	frameD := 0.032

	// Cork surface (double-sided thickness).
	bs.corkboard.AddBox(boardX0+frameT, boardY0+frameT, -0.016, boardX1-frameT, boardY1-frameT, 0.016)
	// Scratched oak outer frame rails.
	bs.scratchedOak.AddBox(boardX0, boardY1-frameT, -frameD, boardX1, boardY1, frameD)
	bs.scratchedOak.AddBox(boardX0, boardY0, -frameD, boardX1, boardY0+frameT, frameD)
	bs.scratchedOak.AddBox(boardX0, boardY0+frameT, -frameD, boardX0+frameT, boardY1-frameT, frameD)
	bs.scratchedOak.AddBox(boardX1-frameT, boardY0+frameT, -frameD, boardX1, boardY1-frameT, frameD)

	// Pivot lock knobs on sides.
	bs.chromeBrass.AddCylinderX(boardX0-0.045, boardX0, 0.5*(boardY0+boardY1), 0, 0.028, 12)
	bs.chromeBrass.AddCylinderX(boardX1, boardX1+0.045, 0.5*(boardY0+boardY1), 0, 0.028, 12)

	// Marker & pin tray ledge across bottom front.
	bs.steelGray.AddBox(boardX0+0.06, boardY0-0.015, frameD, boardX1-0.06, boardY0+0.018, frameD+0.075)
	bs.cautionYellow.AddBox(boardX0+0.18, boardY0+0.018, frameD+0.02, boardX0+0.30, boardY0+0.034, frameD+0.045)
	bs.redString.AddBox(boardX0+0.34, boardY0+0.018, frameD+0.02, boardX0+0.44, boardY0+0.034, frameD+0.045)

	// Pinned evidence cards/photos + push-pins + red investigation string web.
	innerW := (boardX1 - boardX0) - 2*frameT - 0.16
	innerH := (boardY1 - boardY0) - 2*frameT - 0.14
	cols := 4
	rows := 3
	pinNodes := make([][3]float64, 0, cols*rows)

	for r := 0; r < rows; r++ {
		for c := 0; c < cols; c++ {
			u := (float64(c) + 0.5) / float64(cols)
			v := (float64(r) + 0.5) / float64(rows)
			cx := (boardX0 + frameT + 0.08) + u*innerW + rng.RangeF(-0.045, 0.045)
			cy := (boardY0 + frameT + 0.07) + v*innerH + rng.RangeF(-0.035, 0.035)
			cw := 0.15 + rng.RangeF(-0.025, 0.04)
			ch := 0.18 + rng.RangeF(-0.03, 0.04)
			tilt := rng.RangeF(-0.14, 0.14)

			// Paper photo/document card on +Z face.
			bs.pinnedPaper.AddOrientedBox([3]float64{cx, cy, 0.022}, [3]float64{cw, ch, 0.006}, 0, 0, tilt)
			// Accent header strip or mugshot dark block on alternating cards.
			if (r+c)%2 == 0 {
				bs.darkRubber.AddOrientedBox([3]float64{cx, cy + ch*0.10, 0.027}, [3]float64{cw * 0.72, ch * 0.50, 0.003}, 0, 0, tilt)
			} else {
				bs.cautionYellow.AddOrientedBox([3]float64{cx, cy + ch*0.30, 0.027}, [3]float64{cw * 0.78, ch * 0.16, 0.003}, 0, 0, tilt)
			}

			// Push-pin head at top center of card.
			pinPos := [3]float64{cx, cy + ch*0.42, 0.034}
			bs.redString.AddCylinderZ(pinPos[0], pinPos[1], 0.022, 0.040, 0.011, 8)
			pinNodes = append(pinNodes, pinPos)
		}
	}

	// Connect hub nodes with taut red yarn beams.
	if len(pinNodes) >= 8 {
		hub := pinNodes[5]
		for i, target := range pinNodes {
			if i == 5 {
				continue
			}
			if i%2 == 0 || i == 1 || i == 7 || i == 9 {
				bs.redString.AddBeamBetween(hub, target, 0.0055, 0.0055)
			}
		}
		bs.redString.AddBeamBetween(pinNodes[0], pinNodes[4], 0.005, 0.005)
		bs.redString.AddBeamBetween(pinNodes[2], pinNodes[6], 0.005, 0.005)
		bs.redString.AddBeamBetween(pinNodes[3], pinNodes[11], 0.005, 0.005)
	}
}

// -----------------------------------------------------------------------------
// Prop 3: mugshot-wall — Booking height-chart backdrop wall with calibrated
// ruler bars, overhead dual floodlights, standing mat, and booking camera stand.
// -----------------------------------------------------------------------------

func polcBuildMugshotWall(bs *polcBuilderSet, w, d, h float64, rng *polcRNG) {
	hw := w * 0.5
	wallZ := -d * 0.34
	wallT := 0.08

	// Heavy steel backdrop frame + white/off-white height-chart panel.
	bs.steelGray.AddBox(-hw, 0, wallZ-wallT, hw, h, wallZ)
	bs.pinnedPaper.AddBox(-hw+0.07, 0.08, wallZ, hw-0.07, h-0.14, wallZ+0.018)

	// Calibrated horizontal height-measurement stripes (feet/inch intervals).
	for y := 0.90; y <= h-0.22; y += 0.10 {
		thick := 0.009
		if math.Abs(math.Mod(y*10, 5)) < 0.05 {
			thick = 0.016
		}
		bs.darkIron.AddBox(-hw+0.10, y-thick*0.5, wallZ+0.018, hw-0.10, y+thick*0.5, wallZ+0.024)
		// Side tick blocks for visual legibility.
		bs.darkIron.AddBox(-hw+0.10, y-0.018, wallZ+0.018, -hw+0.18, y+0.018, wallZ+0.026)
		bs.darkIron.AddBox(hw-0.18, y-0.018, wallZ+0.018, hw-0.10, y+0.018, wallZ+0.026)
	}

	// Precinct header plaque across top of backdrop.
	bs.darkIron.AddBox(-hw+0.07, h-0.14, wallZ, hw-0.07, h-0.04, wallZ+0.032)
	bs.blueLED.AddBox(-0.42, h-0.115, wallZ+0.032, 0.42, h-0.065, wallZ+0.042)

	// Side structural buttress feet anchoring the wall.
	for _, sx := range []float64{-1, 1} {
		fx := sx * (hw - 0.06)
		bs.darkIron.AddBox(fx-0.04, 0, wallZ-wallT-0.18, fx+0.04, 0.05, wallZ+0.26)
		bs.darkIron.AddBeamBetween([3]float64{fx, 0.04, wallZ - wallT - 0.14}, [3]float64{fx, 0.65, wallZ - wallT}, 0.035, 0.035)
	}

	// Overhead cantilevered studio light bar with dual floodlight housings.
	barZ := wallZ + 0.42
	bs.darkIron.AddBox(-hw+0.14, h-0.06, barZ-0.025, hw-0.14, h-0.01, barZ+0.025)
	for _, sx := range []float64{-1, 1} {
		ax := sx * (hw - 0.24)
		bs.darkIron.AddBox(ax-0.025, h-0.06, wallZ, ax+0.025, h-0.01, barZ)
		// Angled floodlight housing + bright warm diffuser.
		lampC := [3]float64{ax * 0.58, h - 0.11, barZ + 0.04}
		bs.steelGray.AddOrientedBox(lampC, [3]float64{0.34, 0.11, 0.15}, 0.42, 0, 0)
		bs.amberLED.AddOrientedBox(
			polcVecAdd(lampC, [3]float64{0, -0.045, -0.03}),
			[3]float64{0.30, 0.02, 0.11},
			0.42, 0, 0,
		)
	}

	// Dark rubber standing mat with yellow caution foot-position tape.
	matZ0 := wallZ + 0.08
	matZ1 := wallZ + 0.72
	bs.darkRubber.AddBox(-0.65, 0, matZ0, 0.65, 0.016, matZ1)
	bs.cautionYellow.AddBox(-0.46, 0.016, matZ0+0.24, 0.46, 0.021, matZ0+0.29)
	bs.cautionYellow.AddBox(-0.22, 0.016, matZ0+0.29, -0.10, 0.021, matZ0+0.44)
	bs.cautionYellow.AddBox(0.10, 0.016, matZ0+0.29, 0.22, 0.021, matZ0+0.44)

	// Foreground tripod booking camera stand with lens barrel & tally LED.
	camX := rng.RangeF(-0.04, 0.04)
	camZ := d * 0.42
	camY := 1.48
	bs.darkIron.AddCylinderY(camX, 0.56, camY-0.06, camZ, 0.022, 0.018, 10)
	for i := 0; i < 3; i++ {
		ang := float64(i)*2.0*math.Pi/3.0 + 0.3
		foot := [3]float64{camX + 0.32*math.Cos(ang), 0.015, camZ + 0.32*math.Sin(ang)}
		bs.darkIron.AddBeamBetween([3]float64{camX, 0.60, camZ}, foot, 0.022, 0.022)
		bs.darkRubber.AddCylinderY(foot[0], 0, 0.025, foot[2], 0.022, 0.020, 8)
	}
	// Camera body, lens pointing toward backdrop (-Z), and tally LED.
	bs.darkIron.AddBox(camX-0.09, camY-0.06, camZ-0.08, camX+0.09, camY+0.08, camZ+0.08)
	bs.chromeBrass.AddCylinderZ(camX, camY+0.01, camZ-0.17, camZ-0.08, 0.042, 14)
	bs.blueLED.AddCylinderZ(camX, camY+0.01, camZ-0.176, camZ-0.168, 0.028, 12)
	bs.amberLED.AddBox(camX+0.05, camY+0.05, camZ-0.086, camX+0.075, camY+0.07, camZ-0.078)
}

// -----------------------------------------------------------------------------
// Prop 4: holding-bench — Heavy-duty precinct holding-room detainee bench with
// oak seat & backrest slats, bolted floor anchors, and handcuff tether rail.
// -----------------------------------------------------------------------------

func polcBuildHoldingBench(bs *polcBuilderSet, w, d, h float64, rng *polcRNG) {
	hw := w * 0.5
	hd := d * 0.5
	seatY := 0.46

	// Three heavy tubular steel leg frames bolted to floor anchor plates.
	legXs := []float64{-hw + 0.14, 0, hw - 0.14}
	for _, lx := range legXs {
		// Floor anchor plates with chrome bolts.
		for _, fz := range []float64{-hd + 0.08, hd - 0.08} {
			bs.darkIron.AddBox(lx-0.055, 0, fz-0.055, lx+0.055, 0.016, fz+0.055)
			bs.chromeBrass.AddCylinderY(lx-0.032, 0.016, 0.028, fz-0.032, 0.008, 0.008, 6)
			bs.chromeBrass.AddCylinderY(lx+0.032, 0.016, 0.028, fz+0.032, 0.008, 0.008, 6)
		}
		// Front & rear legs + seat support bar.
		bs.steelGray.AddBox(lx-0.026, 0.016, hd-0.105, lx+0.026, seatY-0.03, hd-0.055)
		bs.steelGray.AddBox(lx-0.026, 0.016, -hd+0.055, lx+0.026, seatY-0.03, -hd+0.105)
		bs.steelGray.AddBox(lx-0.028, seatY-0.055, -hd+0.05, lx+0.028, seatY-0.015, hd-0.04)
		// Slightly reclined backrest upright bar.
		bs.steelGray.AddBeamBetween(
			[3]float64{lx, seatY - 0.02, -hd + 0.08},
			[3]float64{lx, h - 0.03, -hd + 0.02},
			0.038, 0.044,
		)
	}

	// Longitudinal steel stretcher tie bar underneath seat.
	bs.darkIron.AddBox(-hw+0.14, 0.18, -0.025, hw-0.14, 0.225, 0.025)

	// Thick scratched-oak seat planks with dark rubber bumper front lip.
	plankCount := 3
	seatSpan := d - 0.14
	plankD := (seatSpan - float64(plankCount-1)*0.016) / float64(plankCount)
	for i := 0; i < plankCount; i++ {
		pz0 := -hd + 0.10 + float64(i)*(plankD+0.016)
		pz1 := pz0 + plankD
		bs.scratchedOak.AddBox(-hw, seatY-0.015, pz0, hw, seatY+0.030, pz1)
	}
	bs.darkRubber.AddBox(-hw, seatY-0.012, hd-0.042, hw, seatY+0.026, hd-0.024)

	// Backrest oak slats.
	for i := 0; i < 2; i++ {
		by0 := seatY + 0.16 + float64(i)*0.145
		by1 := by0 + 0.115
		bz := -hd + 0.065 - float64(i)*0.02
		bs.scratchedOak.AddOrientedBox([3]float64{0, 0.5 * (by0 + by1), bz}, [3]float64{w, by1 - by0, 0.034}, -0.10, 0, 0)
	}

	// Stainless steel handcuff restraint rail & D-rings along upper backrest / front apron.
	railY := seatY + 0.075
	railZ := -hd + 0.115
	bs.chromeBrass.AddCylinderX(-hw+0.12, hw-0.12, railY, railZ, 0.016, 12)
	ringCount := 4
	for i := 0; i < ringCount; i++ {
		rx := -hw + 0.30 + float64(i)*(w-0.60)/float64(ringCount-1) + rng.RangeF(-0.015, 0.015)
		bs.darkIron.AddBox(rx-0.022, railY-0.024, railZ-0.045, rx+0.022, railY+0.024, railZ+0.018)
		bs.chromeBrass.AddCylinderZ(rx, railY, railZ+0.015, railZ+0.042, 0.024, 10)
	}
}

// -----------------------------------------------------------------------------
// Prop 5: dispatch-radio — Multi-bay police dispatch base-station console with
// illuminated displays, VU meters, knobs, gooseneck mic, handset, and antennas.
// -----------------------------------------------------------------------------

func polcBuildDispatchRadio(bs *polcBuilderSet, w, d, h float64, rng *polcRNG) {
	hw := w * 0.5
	hd := d * 0.5
	bodyH := h * 0.54
	footH := 0.022

	// Rubber anti-vibration feet.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			bs.darkRubber.AddCylinderY(sx*(hw-0.06), 0, footH, sz*(hd-0.06), 0.028, 0.030, 10)
		}
	}

	// Main steel radio chassis + angled control console face.
	bs.steelGray.AddBox(-hw, footH, -hd, hw, footH+bodyH, hd*0.42)
	bs.darkIron.AddOrientedBox(
		[3]float64{0, footH + bodyH*0.50, hd * 0.52},
		[3]float64{w - 0.02, bodyH * 0.94, d * 0.42},
		-0.36, 0, 0,
	)

	// Top recessed ventilation grilles.
	for i := 0; i < 6; i++ {
		gx := -hw + 0.08 + float64(i)*(w-0.16)/5.0
		bs.darkIron.AddBox(gx-0.045, footH+bodyH, -hd+0.05, gx+0.045, footH+bodyH+0.010, hd*0.20)
	}

	// Front-panel illuminated frequency display (blue) and twin amber VU meters.
	bs.blueLED.AddOrientedBox([3]float64{-hw * 0.34, footH + bodyH*0.68, hd * 0.67}, [3]float64{w * 0.38, bodyH * 0.24, 0.018}, -0.36, 0, 0)
	bs.amberLED.AddOrientedBox([3]float64{hw * 0.22, footH + bodyH*0.68, hd * 0.67}, [3]float64{w * 0.14, bodyH * 0.20, 0.018}, -0.36, 0, 0)
	bs.amberLED.AddOrientedBox([3]float64{hw * 0.48, footH + bodyH*0.68, hd * 0.67}, [3]float64{w * 0.14, bodyH * 0.20, 0.018}, -0.36, 0, 0)

	// Row of rotary tuning knobs and channel LED indicators.
	knobCount := 6
	for i := 0; i < knobCount; i++ {
		kx := -hw + 0.11 + float64(i)*(w-0.22)/float64(knobCount-1)
		ky := footH + bodyH*0.34
		kz := hd * 0.78
		bs.darkRubber.AddCylinderZ(kx, ky, kz-0.01, kz+0.032, 0.024, 12)
		bs.chromeBrass.AddCylinderZ(kx, ky, kz+0.032, kz+0.038, 0.018, 12)
		// Channel LED above each knob.
		if i%2 == 0 {
			bs.blueLED.AddBox(kx-0.010, ky+0.040, kz-0.020, kx+0.010, ky+0.052, kz+0.002)
		} else {
			bs.amberLED.AddBox(kx-0.010, ky+0.040, kz-0.020, kx+0.010, ky+0.052, kz+0.002)
		}
	}

	// Left-side speaker louver grille.
	for i := 0; i < 5; i++ {
		sy := footH + 0.05 + float64(i)*0.045
		bs.darkIron.AddBox(-hw-0.008, sy, -hd*0.55, -hw, sy+0.020, hd*0.25)
	}

	// Side-mounted dispatch handset on right cradle.
	bs.darkIron.AddBox(hw, footH+bodyH*0.42, -0.06, hw+0.045, footH+bodyH*0.68, 0.08)
	bs.darkRubber.AddOrientedBox([3]float64{hw + 0.055, footH + bodyH*0.55, 0.01}, [3]float64{0.042, 0.045, 0.23}, 0.08, 0, 0)

	// Weighted gooseneck desktop microphone in front-right.
	micX := hw*0.56 + rng.RangeF(-0.02, 0.02)
	micZ := hd * 0.90
	bs.darkIron.AddCylinderY(micX, 0, 0.035, micZ, 0.062, 0.052, 14)
	bs.redString.AddBox(micX-0.022, 0.035, micZ+0.015, micX+0.022, 0.048, micZ+0.042)
	// Curved gooseneck segments.
	p0 := [3]float64{micX, 0.035, micZ - 0.01}
	p1 := [3]float64{micX - 0.01, 0.16, micZ - 0.05}
	p2 := [3]float64{micX - 0.03, 0.27, micZ - 0.02}
	p3 := [3]float64{micX - 0.04, 0.30, micZ + 0.04}
	bs.chromeBrass.AddBeamBetween(p0, p1, 0.012, 0.012)
	bs.chromeBrass.AddBeamBetween(p1, p2, 0.011, 0.011)
	bs.chromeBrass.AddBeamBetween(p2, p3, 0.010, 0.010)
	bs.darkRubber.AddCylinderZ(p3[0], p3[1], p3[2]-0.01, p3[2]+0.042, 0.022, 10)

	// Dual rear telescoping whip antennas reaching full height h.
	for _, sx := range []float64{-1, 1} {
		ax := sx * (hw - 0.12)
		az := -hd + 0.06
		bs.darkIron.AddCylinderY(ax, footH+bodyH, footH+bodyH+0.04, az, 0.020, 0.016, 10)
		bs.chromeBrass.AddCylinderY(ax, footH+bodyH+0.04, h-0.02, az, 0.007, 0.004, 8)
		bs.darkRubber.AddCylinderY(ax, h-0.02, h, az, 0.009, 0.007, 8)
	}
}

// -----------------------------------------------------------------------------
// Prop 6: locker-evidence — Heavy steel chain-of-custody evidence locker bank
// with ventilated doors, padlock hasps, label frames, and security beacon.
// -----------------------------------------------------------------------------

func polcBuildLockerEvidence(bs *polcBuilderSet, w, d, h float64, rng *polcRNG) {
	hw := w * 0.5
	hd := d * 0.5
	plinthH := 0.09
	headerH := 0.12
	bodyTop := h - headerH

	// Dark rubber / iron recessed plinth base.
	bs.darkRubber.AddBox(-hw+0.02, 0, -hd+0.02, hw-0.02, plinthH, hd-0.02)

	// Main steel cabinet carcass.
	bs.steelGray.AddBox(-hw, plinthH, -hd, hw, bodyTop, hd-0.03)
	// Header security rail with caution stripe and amber/blue status LEDs.
	bs.darkIron.AddBox(-hw, bodyTop, -hd, hw, h, hd)
	bs.cautionYellow.AddBox(-hw+0.04, bodyTop+0.018, hd, hw-0.04, bodyTop+0.042, hd+0.008)
	bs.blueLED.AddBox(-0.14, bodyTop+0.058, hd, -0.02, bodyTop+0.092, hd+0.014)
	bs.amberLED.AddBox(0.02, bodyTop+0.058, hd, 0.14, bodyTop+0.092, hd+0.014)

	// 2x3 grid of individual secured evidence compartment doors.
	cols := 2
	rows := 3
	gap := 0.022
	doorW := (w - float64(cols+1)*gap) / float64(cols)
	doorH := (bodyTop - plinthH - float64(rows+1)*gap) / float64(rows)

	for r := 0; r < rows; r++ {
		for c := 0; c < cols; c++ {
			dx0 := -hw + gap + float64(c)*(doorW+gap)
			dx1 := dx0 + doorW
			dy0 := plinthH + gap + float64(r)*(doorH+gap)
			dy1 := dy0 + doorH

			// Recessed door panel.
			bs.steelGray.AddBox(dx0, dy0, hd-0.03, dx1, dy1, hd-0.004)
			// Ventilation louver slots near top of each door.
			for lv := 0; lv < 4; lv++ {
				ly := dy1 - 0.055 - float64(lv)*0.028
				bs.darkIron.AddBox(dx0+0.06, ly-0.006, hd-0.004, dx1-0.06, ly+0.006, hd+0.005)
			}
			// Chain-of-custody label holder + paper tag.
			cx := 0.5 * (dx0 + dx1)
			bs.darkIron.AddBox(cx-0.085, dy1-0.23, hd-0.004, cx+0.085, dy1-0.16, hd+0.006)
			bs.pinnedPaper.AddBox(cx-0.072, dy1-0.22, hd+0.004, cx+0.072, dy1-0.17, hd+0.009)

			// Heavy steel handle, padlock hasp, and brass padlock on right edge.
			hx := dx1 - 0.055
			hy := 0.5 * (dy0 + dy1)
			bs.darkIron.AddBox(hx-0.018, hy-0.065, hd-0.004, hx+0.018, hy+0.065, hd+0.024)
			bs.chromeBrass.AddBox(hx-0.024, hy-0.048, hd+0.022, hx+0.024, hy-0.004, hd+0.044)
			bs.chromeBrass.AddCylinderZ(hx, hy+0.008, hd+0.026, hd+0.038, 0.018, 10)

			// Red tamper-evident seal tag on random compartments.
			if (r+c+int(rng.NextU64()%3))%2 == 0 {
				bs.redString.AddBox(hx-0.035, hy-0.082, hd+0.004, hx-0.008, hy-0.052, hd+0.018)
			}
		}
	}
}

// -----------------------------------------------------------------------------
// Prop 7: barricade-horse — Police street/precinct sawhorse crowd-control
// barricade with A-frame steel legs, caution-striped boards, and flashing beacons.
// -----------------------------------------------------------------------------

func polcBuildBarricadeHorse(bs *polcBuilderSet, w, d, h float64, rng *polcRNG) {
	hw := w * 0.5
	hd := d * 0.5
	boardTop := h - 0.14

	// Left and right A-frame tubular steel legs with rubber feet and crossbars.
	for _, sx := range []float64{-1, 1} {
		lx := sx * (hw - 0.24)
		// Front and rear angled leg beams meeting at top hinge apex.
		apex := [3]float64{lx, boardTop + 0.02, 0}
		frontFoot := [3]float64{lx, 0.02, hd - 0.04}
		rearFoot := [3]float64{lx, 0.02, -hd + 0.04}
		bs.darkIron.AddBeamBetween(frontFoot, apex, 0.040, 0.040)
		bs.darkIron.AddBeamBetween(rearFoot, apex, 0.040, 0.040)
		// Dark rubber anti-slip feet.
		bs.darkRubber.AddBox(lx-0.032, 0, hd-0.08, lx+0.032, 0.032, hd)
		bs.darkRubber.AddBox(lx-0.032, 0, -hd, lx+0.032, 0.032, -hd+0.08)
		// Horizontal A-frame spreader bar.
		bs.steelGray.AddBox(lx-0.018, boardTop*0.36, -hd*0.58, lx+0.018, boardTop*0.40, hd*0.58)
		// Top hinge gusset bracket.
		bs.chromeBrass.AddBox(lx-0.030, boardTop-0.02, -0.045, lx+0.030, boardTop+0.035, 0.045)
	}

	// Upper and lower barrier boards with alternating yellow/dark caution stripes.
	upperY0 := boardTop - 0.22
	upperY1 := boardTop
	lowerY0 := boardTop * 0.44
	lowerY1 := lowerY0 + 0.13

	bs.scratchedOak.AddBox(-hw, upperY0, -0.022, hw, upperY1, 0.022)
	bs.scratchedOak.AddBox(-hw+0.06, lowerY0, -0.018, hw-0.06, lowerY1, 0.018)

	// Caution stripes across front and rear faces of upper board.
	stripeCount := 7
	stripeW := w / float64(stripeCount)
	for i := 0; i < stripeCount; i++ {
		sx0 := -hw + float64(i)*stripeW + 0.008
		sx1 := sx0 + stripeW - 0.016
		if i%2 == 0 {
			bs.cautionYellow.AddBox(sx0, upperY0+0.012, 0.022, sx1, upperY1-0.012, 0.028)
			bs.cautionYellow.AddBox(sx0, upperY0+0.012, -0.028, sx1, upperY1-0.012, -0.022)
		} else {
			bs.darkRubber.AddBox(sx0, upperY0+0.012, 0.022, sx1, upperY1-0.012, 0.028)
			bs.darkRubber.AddBox(sx0, upperY0+0.012, -0.028, sx1, upperY1-0.012, -0.022)
		}
	}
	// Reflective off-white stripe on lower board.
	bs.pinnedPaper.AddBox(-hw+0.12, lowerY0+0.025, 0.018, hw-0.12, lowerY1-0.025, 0.024)
	bs.pinnedPaper.AddBox(-hw+0.12, lowerY0+0.025, -0.024, hw-0.12, lowerY1-0.025, -0.018)

	// Dual top-mounted flashing barricade warning beacons (amber left, blue right).
	beaconOffset := hw - 0.34 + rng.RangeF(-0.03, 0.03)
	for i, sx := range []float64{-1, 1} {
		bx := sx * beaconOffset
		bs.darkIron.AddBox(bx-0.055, boardTop, -0.045, bx+0.055, boardTop+0.042, 0.045)
		if i == 0 {
			bs.amberLED.AddCylinderY(bx, boardTop+0.042, h-0.012, 0, 0.044, 0.038, 12)
		} else {
			bs.blueLED.AddCylinderY(bx, boardTop+0.042, h-0.012, 0, 0.044, 0.038, 12)
		}
		bs.chromeBrass.AddCylinderY(bx, h-0.012, h, 0, 0.040, 0.030, 12)
	}
}

// -----------------------------------------------------------------------------
// Prop 8: precinct-bullpen — Assembled detective bullpen & booking room scene
// combining multiple precinct props on a grounded tile floor and partition wall.
// -----------------------------------------------------------------------------

func polcBuildPrecinctBullpen(bs *polcBuilderSet, w, d, h float64, rng *polcRNG) {
	hw := w * 0.5
	hd := d * 0.5
	floorH := 0.06

	// Precinct floor slab with dark rubber baseboard trim and yellow safety lane.
	bs.steelGray.AddBox(-hw, 0, -hd, hw, floorH, hd)
	bs.cautionYellow.AddBox(-hw+0.16, floorH, hd-0.36, hw-0.16, floorH+0.006, hd-0.28)

	// Rear & left architectural partition walls with oak wainscot chair rail.
	wallT := 0.14
	bs.pinnedPaper.AddBox(-hw, floorH, -hd, hw, h, -hd+wallT)
	bs.steelGray.AddBox(-hw, floorH, -hd+wallT, hw, floorH+0.96, -hd+wallT+0.02)
	bs.scratchedOak.AddBox(-hw, floorH+0.94, -hd+wallT, hw, floorH+1.02, -hd+wallT+0.05)

	bs.pinnedPaper.AddBox(-hw, floorH, -hd+wallT, -hw+wallT, h, hd*0.55)
	bs.steelGray.AddBox(-hw+wallT, floorH, -hd+wallT, -hw+wallT+0.02, floorH+0.96, hd*0.55)
	bs.scratchedOak.AddBox(-hw+wallT, floorH+0.94, -hd+wallT, -hw+wallT+0.05, floorH+1.02, hd*0.55)

	// 1. Primary detective desk (center-left).
	var desk1 polcBuilderSet
	polcBuildDetectiveDesk(&desk1, 1.56, 0.82, 1.18, rng)
	polcAppendSet(bs, &desk1, [3]float64{-hw * 0.24, floorH, -hd * 0.02}, 0, rng.RangeF(-0.06, 0.06), 0, 1.0)

	// 2. Second detective desk facing across the bullpen (center-right).
	var desk2 polcBuilderSet
	polcBuildDetectiveDesk(&desk2, 1.56, 0.82, 1.18, rng)
	polcAppendSet(bs, &desk2, [3]float64{hw * 0.34, floorH, -hd * 0.02}, 0, math.Pi+rng.RangeF(-0.06, 0.06), 0, 1.0)

	// 3. Freestanding evidence board angled behind the left desk.
	var board polcBuilderSet
	polcBuildEvidenceBoard(&board, 1.84, 0.68, 1.92, rng)
	polcAppendSet(bs, &board, [3]float64{-hw * 0.44, floorH, -hd + 0.62}, 0, 0.22, 0, 0.95)

	// 4. Mugshot booking wall station along the rear-right wall.
	var mug polcBuilderSet
	polcBuildMugshotWall(&mug, 2.20, 1.35, 2.25, rng)
	polcAppendSet(bs, &mug, [3]float64{hw * 0.44, floorH, -hd + 0.84}, 0, 0, 0, 0.92)

	// 5. Evidence locker bank flush against the left partition wall.
	var locker polcBuilderSet
	polcBuildLockerEvidence(&locker, 1.32, 0.56, 2.08, rng)
	polcAppendSet(bs, &locker, [3]float64{-hw + 0.46, floorH, hd * 0.14}, 0, math.Pi*0.5, 0, 0.95)

	// 6. Holding bench along the right foreground.
	var bench polcBuilderSet
	polcBuildHoldingBench(&bench, 1.85, 0.62, 0.88, rng)
	polcAppendSet(bs, &bench, [3]float64{hw * 0.42, floorH, hd * 0.54}, 0, math.Pi, 0, 0.96)

	// 7. Dispatch radio console mounted on a steel credenza table near the left-rear corner.
	credX := -hw + 0.66
	credZ := -hd + 1.48
	bs.steelGray.AddBox(credX-0.54, floorH, credZ-0.28, credX+0.54, floorH+0.74, credZ+0.28)
	var radio polcBuilderSet
	polcBuildDispatchRadio(&radio, 0.96, 0.46, 0.68, rng)
	polcAppendSet(bs, &radio, [3]float64{credX, floorH + 0.74, credZ}, 0, math.Pi*0.5, 0, 0.90)

	// 8. Street barricade horse positioned near the bullpen entry corridor.
	var horse polcBuilderSet
	polcBuildBarricadeHorse(&horse, 2.10, 0.84, 1.16, rng)
	polcAppendSet(bs, &horse, [3]float64{-hw * 0.34, floorH, hd * 0.62}, 0, -0.18, 0, 0.88)
}
