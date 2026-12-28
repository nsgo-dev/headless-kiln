package meshgu

import (
	"errors"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mgrdsStyleModern   = "modern"
	mgrdsStyleMilitary = "military"
	mgrdsStyleVintage  = "vintage"

	mgrdsMatAluminum  = "aluminum"
	mgrdsMatConcrete  = "concrete"
	mgrdsMatTimber    = "timber"
	mgrdsMatSteel     = "steel"
	mgrdsMatWeathered = "weathered"

	mgrdsDefaultStyle  = mgrdsStyleModern
	mgrdsDefaultWidth  = 2.4
	mgrdsDefaultDepth  = 2.0
	mgrdsDefaultHeight = 2.8
	mgrdsDefaultOpen   = 0.35
	mgrdsDefaultLit    = true
	mgrdsDefaultSeed   = int64(1)

	mgrdsMinWidth  = 1.4
	mgrdsMaxWidth  = 8.0
	mgrdsMinDepth  = 1.2
	mgrdsMaxDepth  = 6.0
	mgrdsMinHeight = 2.1
	mgrdsMaxHeight = 5.0
	mgrdsEps       = 1e-12
)

type mgrdsSlot int

const (
	mgrdsSlotPrimary mgrdsSlot = iota
	mgrdsSlotTrim
	mgrdsSlotDarkMetal
	mgrdsSlotPlinth
	mgrdsSlotRoof
	mgrdsSlotAccent
	mgrdsSlotInterior
	mgrdsSlotGlass
	mgrdsSlotLampEmissive
	mgrdsSlotBeaconEmissive
	mgrdsSlotCount
)

type mgrdsOptions struct {
	Style    string
	Material string
	Width    float64
	Depth    float64
	Height   float64
	Open     float64
	Lit      bool
	Seed     int64
}

type mgrdsReport struct {
	Output      string     `json:"output,omitempty"`
	Style       string     `json:"style"`
	Material    string     `json:"material"`
	Width       float64    `json:"width"`
	Depth       float64    `json:"depth"`
	Height      float64    `json:"height"`
	Open        float64    `json:"open"`
	Lit         bool       `json:"lit"`
	HasEmissive bool       `json:"hasEmissive"`
	HasUVs      bool       `json:"hasUVs"`
	HasTangents bool       `json:"hasTangents"`
	Seed        int64      `json:"seed"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	Materials   []string   `json:"materials"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mgrdsResult struct {
	clikit.Result
	mgrdsReport
}

func mgrdsValidStyle(s string) bool {
	switch s {
	case mgrdsStyleModern, mgrdsStyleMilitary, mgrdsStyleVintage:
		return true
	default:
		return false
	}
}

func mgrdsValidMaterial(s string) bool {
	switch s {
	case mgrdsMatAluminum, mgrdsMatConcrete, mgrdsMatTimber, mgrdsMatSteel, mgrdsMatWeathered:
		return true
	default:
		return false
	}
}

func mgrdsDefaultMaterialForStyle(style string) string {
	switch style {
	case mgrdsStyleMilitary:
		return mgrdsMatConcrete
	case mgrdsStyleVintage:
		return mgrdsMatTimber
	default:
		return mgrdsMatAluminum
	}
}

// mgrdsPresets maps the -style values of gen mesh guardbooth that build the modern, concrete checkpoint and vintage gatehouse guard shacks kiln gen mesh guardshack made, before it was merged into guardbooth, to that builder's own style names.
var mgrdsPresets = map[string]string{"modern": mgrdsStyleModern, "concrete-checkpoint": mgrdsStyleMilitary, "vintage": mgrdsStyleVintage}

// mgrdsOnly are the flags that only those presets read.
var mgrdsOnly = []string{"width", "depth", "height", "open"}

// mgrdsFlags are those presets' own flags.
type mgrdsFlags struct {
	width  float64
	depth  float64
	height float64
	open   float64
}

func (f *mgrdsFlags) define(fs *flag.FlagSet) {
	fs.Float64Var(&f.width, "width", mgrdsDefaultWidth, "with -style modern, concrete-checkpoint or vintage, booth `width` along X in meters (1.4..8.0)")
	fs.Float64Var(&f.depth, "depth", mgrdsDefaultDepth, "with -style modern, concrete-checkpoint or vintage, booth `depth` along Z in meters (1.2..6.0)")
	fs.Float64Var(&f.height, "height", mgrdsDefaultHeight, "with -style modern, concrete-checkpoint or vintage, booth `height` along Y in meters (2.1..5.0)")
	fs.Float64Var(&f.open, "open", mgrdsDefaultOpen, "with -style modern, concrete-checkpoint or vintage, sliding pass window and hinged entrance door opening `fraction` in [0.0, 1.0]")
}

// mgrdsArgs are the guard booth flags those presets read besides their own.
type mgrdsArgs struct {
	preset string
	finish string
	lit    bool
	seed   int64
	out    string
	asJSON bool
	flags  mgrdsFlags
}

// mgrdsRun builds -style modern, concrete-checkpoint or vintage with that builder's own defaults for the flags left unset: the style's own cladding, -lit and -seed 1; -finish takes aluminum, concrete, timber, steel or weathered with them.
func mgrdsRun(a *clikit.IO, set map[string]bool, v mgrdsArgs) error {
	for _, name := range []string{"scale", "gate", "gate-open"} {
		if set[name] {
			return clikit.Usagef("-%s does not apply to -style %s", name, v.preset)
		}
	}
	material := ""
	if set["finish"] {
		material = v.finish
	}
	lit := mgrdsDefaultLit
	if set["lit"] {
		lit = v.lit
	}
	seed := mgrdsDefaultSeed
	if set["seed"] {
		seed = v.seed
	}

	opts, err := mgrdsNormalizeOptions(mgrdsOptions{
		Style:    mgrdsPresets[v.preset],
		Material: material,
		Width:    v.flags.width,
		Depth:    v.flags.depth,
		Height:   v.flags.height,
		Open:     v.flags.open,
		Lit:      lit,
		Seed:     seed,
	})
	if err != nil {
		return clikit.Usagef("%v", err)
	}

	rep, err := mgrdsWriteGLB(v.out, opts)
	if err != nil {
		return err
	}

	doc := mgrdsResult{
		Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshguardbooth"},
		mgrdsReport: rep,
	}
	if !v.asJSON {
		fmt.Fprintf(a.Stdout, "%s (style=%s, material=%s, %.2fx%.2fx%.2fm, open=%.2f, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
			rep.Output, rep.Style, rep.Material, rep.Width, rep.Depth, rep.Height, rep.Open, rep.Lit,
			rep.Vertices, rep.Triangles, rep.Submeshes)
	}
	return a.Finish(v.asJSON, &doc, &doc.Result)
}

func mgrdsNormalizeOptions(opts mgrdsOptions) (mgrdsOptions, error) {
	styleNorm := strings.ToLower(strings.TrimSpace(opts.Style))
	if styleNorm == "" {
		styleNorm = mgrdsDefaultStyle
	}
	if !mgrdsValidStyle(styleNorm) {
		return mgrdsOptions{}, fmt.Errorf("-style must be modern, military, or vintage, got %q", opts.Style)
	}

	matNorm := strings.ToLower(strings.TrimSpace(opts.Material))
	if matNorm == "" {
		matNorm = mgrdsDefaultMaterialForStyle(styleNorm)
	} else if !mgrdsValidMaterial(matNorm) {
		return mgrdsOptions{}, fmt.Errorf("-material must be aluminum, concrete, timber, steel, or weathered, got %q", opts.Material)
	}

	if math.IsNaN(opts.Width) || math.IsInf(opts.Width, 0) || opts.Width < mgrdsMinWidth || opts.Width > mgrdsMaxWidth {
		return mgrdsOptions{}, fmt.Errorf("-width must be finite and in [%.1f, %.1f], got %v", mgrdsMinWidth, mgrdsMaxWidth, opts.Width)
	}
	if math.IsNaN(opts.Depth) || math.IsInf(opts.Depth, 0) || opts.Depth < mgrdsMinDepth || opts.Depth > mgrdsMaxDepth {
		return mgrdsOptions{}, fmt.Errorf("-depth must be finite and in [%.1f, %.1f], got %v", mgrdsMinDepth, mgrdsMaxDepth, opts.Depth)
	}
	if math.IsNaN(opts.Height) || math.IsInf(opts.Height, 0) || opts.Height < mgrdsMinHeight || opts.Height > mgrdsMaxHeight {
		return mgrdsOptions{}, fmt.Errorf("-height must be finite and in [%.1f, %.1f], got %v", mgrdsMinHeight, mgrdsMaxHeight, opts.Height)
	}
	if math.IsNaN(opts.Open) || math.IsInf(opts.Open, 0) || opts.Open < 0.0 || opts.Open > 1.0 {
		return mgrdsOptions{}, fmt.Errorf("-open must be finite and in [0.0, 1.0], got %v", opts.Open)
	}

	return mgrdsOptions{
		Style:    styleNorm,
		Material: matNorm,
		Width:    opts.Width,
		Depth:    opts.Depth,
		Height:   opts.Height,
		Open:     opts.Open,
		Lit:      opts.Lit,
		Seed:     opts.Seed,
	}, nil
}

// -----------------------------------------------------------------------------
// Deterministic PRNG & rigid 3D transforms
// -----------------------------------------------------------------------------

type mgrdsRNG struct {
	state uint64
}

func mgrdsNewRNG(seed int64) *mgrdsRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mgrdsRNG{state: s}
}

func (r *mgrdsRNG) nextU64() uint64 {
	x := r.state
	x ^= x << 13
	x ^= x >> 7
	x ^= x << 17
	r.state = x
	return x
}

func (r *mgrdsRNG) float64() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mgrdsRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

type mgrdsTransform struct {
	pos   [3]float64
	right [3]float64
	up    [3]float64
	fwd   [3]float64
}

func mgrdsIdentity() mgrdsTransform {
	return mgrdsTransform{
		right: [3]float64{1, 0, 0},
		up:    [3]float64{0, 1, 0},
		fwd:   [3]float64{0, 0, 1},
	}
}

func mgrdsTranslate(x, y, z float64) mgrdsTransform {
	t := mgrdsIdentity()
	t.pos = [3]float64{x, y, z}
	return t
}

func mgrdsRotX(rad float64) mgrdsTransform {
	c, s := math.Cos(rad), math.Sin(rad)
	return mgrdsTransform{
		right: [3]float64{1, 0, 0},
		up:    [3]float64{0, c, s},
		fwd:   [3]float64{0, -s, c},
	}
}

func mgrdsRotY(rad float64) mgrdsTransform {
	c, s := math.Cos(rad), math.Sin(rad)
	return mgrdsTransform{
		right: [3]float64{c, 0, -s},
		up:    [3]float64{0, 1, 0},
		fwd:   [3]float64{s, 0, c},
	}
}

func mgrdsRotZ(rad float64) mgrdsTransform {
	c, s := math.Cos(rad), math.Sin(rad)
	return mgrdsTransform{
		right: [3]float64{c, s, 0},
		up:    [3]float64{-s, c, 0},
		fwd:   [3]float64{0, 0, 1},
	}
}

func (t mgrdsTransform) vec(x, y, z float64) [3]float64 {
	return [3]float64{
		t.right[0]*x + t.up[0]*y + t.fwd[0]*z,
		t.right[1]*x + t.up[1]*y + t.fwd[1]*z,
		t.right[2]*x + t.up[2]*y + t.fwd[2]*z,
	}
}

func (t mgrdsTransform) point(x, y, z float64) [3]float64 {
	v := t.vec(x, y, z)
	return [3]float64{t.pos[0] + v[0], t.pos[1] + v[1], t.pos[2] + v[2]}
}

func (t mgrdsTransform) mul(o mgrdsTransform) mgrdsTransform {
	return mgrdsTransform{
		pos:   t.point(o.pos[0], o.pos[1], o.pos[2]),
		right: t.vec(o.right[0], o.right[1], o.right[2]),
		up:    t.vec(o.up[0], o.up[1], o.up[2]),
		fwd:   t.vec(o.fwd[0], o.fwd[1], o.fwd[2]),
	}
}

func mgrdsNorm3(v [3]float64) [3]float64 {
	l := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	if l < mgrdsEps {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{v[0] / l, v[1] / l, v[2] / l}
}

// -----------------------------------------------------------------------------
// Mesh builder primitives
// -----------------------------------------------------------------------------

type mgrdsSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mgrdsBuilder struct {
	slots [mgrdsSlotCount]*mgrdsSubmesh
}

func mgrdsNewBuilder() *mgrdsBuilder {
	b := &mgrdsBuilder{}
	for i := range b.slots {
		b.slots[i] = &mgrdsSubmesh{}
	}
	return b
}

func (s *mgrdsSubmesh) addVert(p, n [3]float64, u, v float64) uint32 {
	nn := mgrdsNorm3(n)
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
	s.normals = append(s.normals, math3d.Vec3{X: float32(nn[0]), Y: float32(nn[1]), Z: float32(nn[2])})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (s *mgrdsSubmesh) addTri(a, b, c uint32) {
	s.indices = append(s.indices, a, b, c)
}

func (s *mgrdsSubmesh) addQuad(p0, p1, p2, p3, n [3]float64, u0, v0, u1, v1 float64) {
	i0 := s.addVert(p0, n, u0, v0)
	i1 := s.addVert(p1, n, u1, v0)
	i2 := s.addVert(p2, n, u1, v1)
	i3 := s.addVert(p3, n, u0, v1)
	s.addTri(i0, i1, i2)
	s.addTri(i0, i2, i3)
}

func (b *mgrdsBuilder) addBoxT(slot mgrdsSlot, tf mgrdsTransform, sx, sy, sz float64) {
	if sx <= mgrdsEps || sy <= mgrdsEps || sz <= mgrdsEps {
		return
	}
	sub := b.slots[slot]
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5

	type face struct {
		pts [4][3]float64
		n   [3]float64
		u   float64
		v   float64
	}
	faces := [6]face{
		// +Z
		{pts: [4][3]float64{{-hx, -hy, hz}, {hx, -hy, hz}, {hx, hy, hz}, {-hx, hy, hz}}, n: [3]float64{0, 0, 1}, u: sx, v: sy},
		// -Z
		{pts: [4][3]float64{{hx, -hy, -hz}, {-hx, -hy, -hz}, {-hx, hy, -hz}, {hx, hy, -hz}}, n: [3]float64{0, 0, -1}, u: sx, v: sy},
		// +X
		{pts: [4][3]float64{{hx, -hy, hz}, {hx, -hy, -hz}, {hx, hy, -hz}, {hx, hy, hz}}, n: [3]float64{1, 0, 0}, u: sz, v: sy},
		// -X
		{pts: [4][3]float64{{-hx, -hy, -hz}, {-hx, -hy, hz}, {-hx, hy, hz}, {-hx, hy, -hz}}, n: [3]float64{-1, 0, 0}, u: sz, v: sy},
		// +Y
		{pts: [4][3]float64{{-hx, hy, hz}, {hx, hy, hz}, {hx, hy, -hz}, {-hx, hy, -hz}}, n: [3]float64{0, 1, 0}, u: sx, v: sz},
		// -Y
		{pts: [4][3]float64{{-hx, -hy, -hz}, {hx, -hy, -hz}, {hx, -hy, hz}, {-hx, -hy, hz}}, n: [3]float64{0, -1, 0}, u: sx, v: sz},
	}

	for _, f := range faces {
		wn := mgrdsNorm3(tf.vec(f.n[0], f.n[1], f.n[2]))
		p0 := tf.point(f.pts[0][0], f.pts[0][1], f.pts[0][2])
		p1 := tf.point(f.pts[1][0], f.pts[1][1], f.pts[1][2])
		p2 := tf.point(f.pts[2][0], f.pts[2][1], f.pts[2][2])
		p3 := tf.point(f.pts[3][0], f.pts[3][1], f.pts[3][2])
		sub.addQuad(p0, p1, p2, p3, wn, 0, 0, f.u, f.v)
	}
}

func (b *mgrdsBuilder) addBox(slot mgrdsSlot, cx, cy, cz, sx, sy, sz float64) {
	b.addBoxT(slot, mgrdsTranslate(cx, cy, cz), sx, sy, sz)
}

func (b *mgrdsBuilder) addBoxMinMax(slot mgrdsSlot, x0, y0, z0, x1, y1, z1 float64) {
	b.addBox(slot, (x0+x1)*0.5, (y0+y1)*0.5, (z0+z1)*0.5, math.Abs(x1-x0), math.Abs(y1-y0), math.Abs(z1-z0))
}

func (b *mgrdsBuilder) addFrustumT(slot mgrdsSlot, tf mgrdsTransform, rBot, rTop, h float64, segs int, capBot, capTop bool) {
	if h <= mgrdsEps || (rBot <= mgrdsEps && rTop <= mgrdsEps) || segs < 3 {
		return
	}
	sub := b.slots[slot]
	hy := h * 0.5
	slope := (rBot - rTop) / h

	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		n0 := mgrdsNorm3(tf.vec(c0, slope, s0))
		n1 := mgrdsNorm3(tf.vec(c1, slope, s1))

		pB0 := tf.point(rBot*c0, -hy, rBot*s0)
		pB1 := tf.point(rBot*c1, -hy, rBot*s1)
		pT0 := tf.point(rTop*c0, hy, rTop*s0)
		pT1 := tf.point(rTop*c1, hy, rTop*s1)

		iB0 := sub.addVert(pB0, n0, u0, 0)
		iB1 := sub.addVert(pB1, n1, u1, 0)
		iT1 := sub.addVert(pT1, n1, u1, h)
		iT0 := sub.addVert(pT0, n0, u0, h)
		sub.addTri(iB0, iT0, iT1)
		sub.addTri(iB0, iT1, iB1)
	}

	if capTop && rTop > mgrdsEps {
		wn := mgrdsNorm3(tf.vec(0, 1, 0))
		center := sub.addVert(tf.point(0, hy, 0), wn, 0.5, 0.5)
		ring := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			a := 2 * math.Pi * float64(i) / float64(segs)
			c, s := math.Cos(a), math.Sin(a)
			ring[i] = sub.addVert(tf.point(rTop*c, hy, rTop*s), wn, 0.5+0.5*c, 0.5+0.5*s)
		}
		for i := 0; i < segs; i++ {
			sub.addTri(center, ring[(i+1)%segs], ring[i])
		}
	}

	if capBot && rBot > mgrdsEps {
		wn := mgrdsNorm3(tf.vec(0, -1, 0))
		center := sub.addVert(tf.point(0, -hy, 0), wn, 0.5, 0.5)
		ring := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			a := 2 * math.Pi * float64(i) / float64(segs)
			c, s := math.Cos(a), math.Sin(a)
			ring[i] = sub.addVert(tf.point(rBot*c, -hy, rBot*s), wn, 0.5+0.5*c, 0.5+0.5*s)
		}
		for i := 0; i < segs; i++ {
			sub.addTri(center, ring[i], ring[(i+1)%segs])
		}
	}
}

func (b *mgrdsBuilder) addCylinder(slot mgrdsSlot, cx, cy, cz, r, h float64, segs int) {
	b.addFrustumT(slot, mgrdsTranslate(cx, cy, cz), r, r, h, segs, true, true)
}

func (b *mgrdsBuilder) addSandbagT(slot mgrdsSlot, tf mgrdsTransform, length, height, depth float64) {
	// Pillowed 5-ring lofted sandbag along local X axis.
	sub := b.slots[slot]
	rings := []struct {
		x  float64
		sy float64
		sz float64
	}{
		{-length * 0.50, height * 0.20, depth * 0.42},
		{-length * 0.34, height * 0.46, depth * 0.50},
		{0, height * 0.50, depth * 0.52},
		{length * 0.34, height * 0.46, depth * 0.50},
		{length * 0.50, height * 0.20, depth * 0.42},
	}
	const segs = 10

	ringPts := make([][][3]float64, len(rings))
	ringNrm := make([][][3]float64, len(rings))
	for rIdx, r := range rings {
		ringPts[rIdx] = make([][3]float64, segs)
		ringNrm[rIdx] = make([][3]float64, segs)
		for j := 0; j < segs; j++ {
			a := 2 * math.Pi * float64(j) / float64(segs)
			ca, sa := math.Cos(a), math.Sin(a)
			// Flatten underside slightly for realistic resting weight.
			yLocal := r.sy * sa
			if sa < 0 {
				yLocal *= 0.85
			}
			zLocal := r.sz * ca
			ringPts[rIdx][j] = tf.point(r.x, yLocal, zLocal)
			ringNrm[rIdx][j] = mgrdsNorm3(tf.vec(0, sa/math.Max(r.sy, 0.01), ca/math.Max(r.sz, 0.01)))
		}
	}

	for rIdx := 0; rIdx < len(rings)-1; rIdx++ {
		u0 := float64(rIdx) / float64(len(rings)-1)
		u1 := float64(rIdx+1) / float64(len(rings)-1)
		for j := 0; j < segs; j++ {
			jn := (j + 1) % segs
			v0 := float64(j) / float64(segs)
			v1 := float64(j+1) / float64(segs)
			i0 := sub.addVert(ringPts[rIdx][j], ringNrm[rIdx][j], u0, v0)
			i1 := sub.addVert(ringPts[rIdx+1][j], ringNrm[rIdx+1][j], u1, v0)
			i2 := sub.addVert(ringPts[rIdx+1][jn], ringNrm[rIdx+1][jn], u1, v1)
			i3 := sub.addVert(ringPts[rIdx][jn], ringNrm[rIdx][jn], u0, v1)
			sub.addTri(i0, i1, i2)
			sub.addTri(i0, i2, i3)
		}
	}

	// End caps at -X and +X.
	nNeg := mgrdsNorm3(tf.vec(-1, 0, 0))
	cNeg := sub.addVert(tf.point(-length*0.50, 0, 0), nNeg, 0.5, 0.5)
	capNeg := make([]uint32, segs)
	for j := 0; j < segs; j++ {
		capNeg[j] = sub.addVert(ringPts[0][j], nNeg, 0.5, 0.5)
	}
	for j := 0; j < segs; j++ {
		sub.addTri(cNeg, capNeg[j], capNeg[(j+1)%segs])
	}

	nPos := mgrdsNorm3(tf.vec(1, 0, 0))
	cPos := sub.addVert(tf.point(length*0.50, 0, 0), nPos, 0.5, 0.5)
	capPos := make([]uint32, segs)
	for j := 0; j < segs; j++ {
		capPos[j] = sub.addVert(ringPts[len(rings)-1][j], nPos, 0.5, 0.5)
	}
	for j := 0; j < segs; j++ {
		sub.addTri(cPos, capPos[(j+1)%segs], capPos[j])
	}
}

func (b *mgrdsBuilder) addGableTriangle(slot mgrdsSlot, x, yBase, yPeak, halfSpanZ, thickness float64) {
	// Triangular gable end wall centered at X=x with thickness along X.
	sub := b.slots[slot]
	hx := thickness * 0.5
	p0L := [3]float64{x - hx, yBase, -halfSpanZ}
	p1L := [3]float64{x - hx, yBase, halfSpanZ}
	p2L := [3]float64{x - hx, yPeak, 0}

	p0R := [3]float64{x + hx, yBase, -halfSpanZ}
	p1R := [3]float64{x + hx, yBase, halfSpanZ}
	p2R := [3]float64{x + hx, yPeak, 0}

	// -X face
	i0 := sub.addVert(p0L, [3]float64{-1, 0, 0}, 0, 0)
	i1 := sub.addVert(p1L, [3]float64{-1, 0, 0}, halfSpanZ*2, 0)
	i2 := sub.addVert(p2L, [3]float64{-1, 0, 0}, halfSpanZ, yPeak-yBase)
	sub.addTri(i0, i1, i2)

	// +X face
	j0 := sub.addVert(p0R, [3]float64{1, 0, 0}, 0, 0)
	j1 := sub.addVert(p2R, [3]float64{1, 0, 0}, halfSpanZ, yPeak-yBase)
	j2 := sub.addVert(p1R, [3]float64{1, 0, 0}, halfSpanZ*2, 0)
	sub.addTri(j0, j1, j2)

	// Bottom edge
	sub.addQuad(p0L, p0R, p1R, p1L, [3]float64{0, -1, 0}, 0, 0, thickness, halfSpanZ*2)
	// Slope -Z
	nNeg := mgrdsNorm3([3]float64{0, halfSpanZ, -(yPeak - yBase)})
	sub.addQuad(p0L, p2L, p2R, p0R, nNeg, 0, 0, halfSpanZ, thickness)
	// Slope +Z
	nPos := mgrdsNorm3([3]float64{0, halfSpanZ, yPeak - yBase})
	sub.addQuad(p2L, p1L, p1R, p2R, nPos, 0, 0, halfSpanZ, thickness)
}

// -----------------------------------------------------------------------------
// Material palettes
// -----------------------------------------------------------------------------

type mgrdsPalette struct {
	primaryName string
	primary     [3]float32
	primaryR    float32
	primaryM    float32

	trimName string
	trim     [3]float32
	trimR    float32
	trimM    float32

	darkName string
	dark     [3]float32
	darkR    float32
	darkM    float32

	plinthName string
	plinth     [3]float32
	plinthR    float32
	plinthM    float32

	roofName string
	roof     [3]float32
	roofR    float32
	roofM    float32

	accentName string
	accent     [3]float32
	accentR    float32
	accentM    float32

	interiorName string
	interior     [3]float32
	interiorR    float32
	interiorM    float32

	glassName  string
	glass      [3]float32
	glassAlpha float32

	lampName string
	lampBase [3]float32
	lampGlow [3]float32

	beaconName string
	beaconBase [3]float32
	beaconGlow [3]float32
}

func mgrdsSelectPalette(style, matPreset string) mgrdsPalette {
	var pal mgrdsPalette

	switch style {
	case mgrdsStyleMilitary:
		pal = mgrdsPalette{
			primaryName:  "checkpoint_concrete",
			primary:      [3]float32{0.52, 0.53, 0.50},
			primaryR:     0.86,
			primaryM:     0.02,
			trimName:     "olive_drab_steel",
			trim:         [3]float32{0.26, 0.30, 0.21},
			trimR:        0.58,
			trimM:        0.45,
			darkName:     "gunmetal_iron",
			dark:         [3]float32{0.14, 0.15, 0.16},
			darkR:        0.45,
			darkM:        0.75,
			plinthName:   "reinforced_curb_concrete",
			plinth:       [3]float32{0.44, 0.45, 0.43},
			plinthR:      0.90,
			plinthM:      0.02,
			roofName:     "blast_slab_concrete",
			roof:         [3]float32{0.42, 0.43, 0.40},
			roofR:        0.85,
			roofM:        0.05,
			accentName:   "burlap_sandbag",
			accent:       [3]float32{0.58, 0.52, 0.39},
			accentR:      0.92,
			accentM:      0.00,
			interiorName: "military_field_desk",
			interior:     [3]float32{0.30, 0.32, 0.26},
			interiorR:    0.62,
			interiorM:    0.25,
			glassName:    "ballistic_tinted_glass",
			glass:        [3]float32{0.46, 0.58, 0.54},
			glassAlpha:   0.40,
			lampName:     "searchlight_lens",
			lampBase:     [3]float32{0.96, 0.94, 0.86},
			lampGlow:     [3]float32{2.6, 2.4, 1.9},
			beaconName:   "checkpoint_red_beacon",
			beaconBase:   [3]float32{0.92, 0.18, 0.14},
			beaconGlow:   [3]float32{2.4, 0.32, 0.20},
		}
	case mgrdsStyleVintage:
		pal = mgrdsPalette{
			primaryName:  "painted_clapboard_wood",
			primary:      [3]float32{0.74, 0.70, 0.60},
			primaryR:     0.78,
			primaryM:     0.00,
			trimName:     "railway_green_trim",
			trim:         [3]float32{0.18, 0.30, 0.22},
			trimR:        0.65,
			trimM:        0.02,
			darkName:     "wrought_iron_hardware",
			dark:         [3]float32{0.16, 0.15, 0.14},
			darkR:        0.52,
			darkM:        0.78,
			plinthName:   "stone_sleeper_plinth",
			plinth:       [3]float32{0.46, 0.44, 0.41},
			plinthR:      0.88,
			plinthM:      0.02,
			roofName:     "corrugated_slate_roof",
			roof:         [3]float32{0.28, 0.25, 0.24},
			roofR:        0.72,
			roofM:        0.35,
			accentName:   "weathered_brass_sign",
			accent:       [3]float32{0.68, 0.52, 0.24},
			accentR:      0.38,
			accentM:      0.72,
			interiorName: "varnished_oak_desk",
			interior:     [3]float32{0.44, 0.28, 0.16},
			interiorR:    0.55,
			interiorM:    0.02,
			glassName:    "vintage_pane_glass",
			glass:        [3]float32{0.66, 0.74, 0.72},
			glassAlpha:   0.34,
			lampName:     "warm_lantern_glass",
			lampBase:     [3]float32{0.98, 0.85, 0.58},
			lampGlow:     [3]float32{2.2, 1.55, 0.72},
			beaconName:   "signal_amber_lamp",
			beaconBase:   [3]float32{0.95, 0.62, 0.18},
			beaconGlow:   [3]float32{2.1, 1.15, 0.25},
		}
	default: // modern
		pal = mgrdsPalette{
			primaryName:  "anodized_aluminum_panel",
			primary:      [3]float32{0.76, 0.79, 0.82},
			primaryR:     0.32,
			primaryM:     0.78,
			trimName:     "charcoal_mullion_frame",
			trim:         [3]float32{0.18, 0.20, 0.23},
			trimR:        0.38,
			trimM:        0.62,
			darkName:     "powdercoat_steel",
			dark:         [3]float32{0.12, 0.13, 0.15},
			darkR:        0.42,
			darkM:        0.72,
			plinthName:   "curb_island_concrete",
			plinth:       [3]float32{0.56, 0.57, 0.56},
			plinthR:      0.86,
			plinthM:      0.02,
			roofName:     "fascia_cladding_silver",
			roof:         [3]float32{0.24, 0.27, 0.31},
			roofR:        0.34,
			roofM:        0.68,
			accentName:   "safety_yellow_bollard",
			accent:       [3]float32{0.90, 0.70, 0.10},
			accentR:      0.42,
			accentM:      0.12,
			interiorName: "laminate_guard_desk",
			interior:     [3]float32{0.48, 0.45, 0.41},
			interiorR:    0.48,
			interiorM:    0.05,
			glassName:    "architectural_tinted_glass",
			glass:        [3]float32{0.48, 0.64, 0.72},
			glassAlpha:   0.36,
			lampName:     "led_security_panel",
			lampBase:     [3]float32{0.92, 0.96, 1.00},
			lampGlow:     [3]float32{2.2, 2.35, 2.5},
			beaconName:   "status_amber_beacon",
			beaconBase:   [3]float32{0.96, 0.68, 0.16},
			beaconGlow:   [3]float32{2.3, 1.4, 0.25},
		}
	}

	// Apply explicit material preset override on primary cladding (and harmonize trim/roof if needed).
	switch matPreset {
	case mgrdsMatAluminum:
		pal.primaryName = "anodized_aluminum_panel"
		pal.primary = [3]float32{0.76, 0.79, 0.82}
		pal.primaryR = 0.32
		pal.primaryM = 0.78
	case mgrdsMatConcrete:
		pal.primaryName = "cast_concrete_wall"
		pal.primary = [3]float32{0.54, 0.55, 0.52}
		pal.primaryR = 0.86
		pal.primaryM = 0.02
	case mgrdsMatTimber:
		pal.primaryName = "painted_timber_siding"
		pal.primary = [3]float32{0.62, 0.44, 0.28}
		pal.primaryR = 0.76
		pal.primaryM = 0.00
	case mgrdsMatSteel:
		pal.primaryName = "galvanized_steel_cladding"
		pal.primary = [3]float32{0.48, 0.52, 0.56}
		pal.primaryR = 0.40
		pal.primaryM = 0.82
	case mgrdsMatWeathered:
		pal.primaryName = "weathered_patina_cladding"
		pal.primary = [3]float32{0.44, 0.36, 0.30}
		pal.primaryR = 0.84
		pal.primaryM = 0.28
	}

	return pal
}

// -----------------------------------------------------------------------------
// Architectural assembly
// -----------------------------------------------------------------------------

type mgrdsLayout struct {
	w        float64 // booth outer width X
	d        float64 // booth outer depth Z
	h        float64 // overall height Y
	hw       float64
	hd       float64
	wallT    float64
	curbH    float64
	floorY   float64
	sillY    float64
	headerY  float64
	roofTopY float64
	doorZ0   float64 // doorway opening Z min on +X wall
	doorZ1   float64 // doorway opening Z max on +X wall
	doorTopY float64
}

func mgrdsComputeLayout(opts mgrdsOptions) mgrdsLayout {
	w, d, h := opts.Width, opts.Depth, opts.Height
	curbH := 0.16
	wallT := 0.09
	if opts.Style == mgrdsStyleMilitary {
		wallT = 0.15
		curbH = 0.18
	} else if opts.Style == mgrdsStyleVintage {
		wallT = 0.11
		curbH = 0.14
	}

	floorY := curbH + 0.04
	sillY := floorY + math.Min(0.95, (h-floorY)*0.37)

	roofThick := 0.24
	if opts.Style == mgrdsStyleVintage {
		roofThick = math.Max(0.46, h*0.18)
	} else if opts.Style == mgrdsStyleMilitary {
		roofThick = 0.28
	}
	headerY := h - roofThick
	if headerY < sillY+0.78 {
		headerY = sillY + 0.78
	}

	// Doorway on +X side wall, biased slightly toward -Z so the front desk has clearance.
	doorW := math.Min(0.84, d*0.56)
	doorCenterZ := -d*0.5 + wallT + 0.12 + doorW*0.5
	if doorCenterZ+doorW*0.5 > d*0.5-wallT-0.14 {
		doorCenterZ = 0
	}
	doorTopY := math.Min(headerY-0.05, floorY+2.02)

	return mgrdsLayout{
		w:        w,
		d:        d,
		h:        h,
		hw:       w * 0.5,
		hd:       d * 0.5,
		wallT:    wallT,
		curbH:    curbH,
		floorY:   floorY,
		sillY:    sillY,
		headerY:  headerY,
		roofTopY: h,
		doorZ0:   doorCenterZ - doorW*0.5,
		doorZ1:   doorCenterZ + doorW*0.5,
		doorTopY: doorTopY,
	}
}

func mgrdsBuildPlinth(b *mgrdsBuilder, L mgrdsLayout, opts mgrdsOptions) {
	padX := 0.34
	padZ := 0.34
	if opts.Style == mgrdsStyleMilitary {
		padX = 0.48
		padZ = 0.48
	}

	// Lower concrete curb island base grounded at y = 0.
	pw := L.w + padX*2
	pd := L.d + padZ*2
	b.addBoxMinMax(mgrdsSlotPlinth, -pw*0.5, 0, -pd*0.5, pw*0.5, L.curbH*0.72, pd*0.5)
	// Upper chamfered curb crown step.
	b.addBoxMinMax(mgrdsSlotPlinth, -pw*0.5+0.03, L.curbH*0.72, -pd*0.5+0.03, pw*0.5-0.03, L.curbH, pd*0.5-0.03)
	// Interior floor slab.
	b.addBoxMinMax(mgrdsSlotDarkMetal, -L.hw+0.02, L.curbH, -L.hd+0.02, L.hw-0.02, L.floorY, L.hd-0.02)

	// Entry threshold step outside the +X doorway.
	b.addBoxMinMax(mgrdsSlotDarkMetal, L.hw-0.02, L.curbH, L.doorZ0-0.04, L.hw+0.20, L.floorY-0.01, L.doorZ1+0.04)

	// Safety curb edge bumper stripes / corner bollards.
	switch opts.Style {
	case mgrdsStyleModern:
		// Safety yellow painted front curb bumper strip.
		b.addBoxMinMax(mgrdsSlotAccent, -pw*0.5+0.06, L.curbH*0.20, pd*0.5-0.02, pw*0.5-0.06, L.curbH*0.65, pd*0.5+0.01)
		// 4 steel crash bollards at the curb corners.
		bx := pw*0.5 - 0.14
		bz := pd*0.5 - 0.14
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				b.addCylinder(mgrdsSlotAccent, sx*bx, L.curbH+0.42, sz*bz, 0.055, 0.84, 14)
				b.addCylinder(mgrdsSlotDarkMetal, sx*bx, L.curbH+0.78, sz*bz, 0.058, 0.08, 14)
				b.addCylinder(mgrdsSlotDarkMetal, sx*bx, L.curbH+0.03, sz*bz, 0.085, 0.06, 14)
			}
		}
	case mgrdsStyleMilitary:
		// Heavy angled steel corner bumper posts.
		bx := pw*0.5 - 0.16
		bz := pd*0.5 - 0.16
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				b.addCylinder(mgrdsSlotDarkMetal, sx*bx, L.curbH+0.38, sz*bz, 0.065, 0.76, 12)
				b.addBox(mgrdsSlotPlinth, sx*bx, L.curbH+0.06, sz*bz, 0.20, 0.12, 0.20)
			}
		}
	case mgrdsStyleVintage:
		// Timber foundation sill skirt & corner stone pier caps.
		b.addBoxMinMax(mgrdsSlotTrim, -L.hw-0.05, L.curbH, -L.hd-0.05, L.hw+0.05, L.curbH+0.08, L.hd+0.05)
	}
}

func mgrdsBuildLowerWalls(b *mgrdsBuilder, L mgrdsLayout, opts mgrdsOptions, rng *mgrdsRNG) {
	wt := L.wallT
	// Front (+Z), Back (-Z), Left (-X) solid wainscot walls from floorY to sillY.
	b.addBoxMinMax(mgrdsSlotPrimary, -L.hw, L.floorY, L.hd-wt, L.hw, L.sillY, L.hd)
	b.addBoxMinMax(mgrdsSlotPrimary, -L.hw, L.floorY, -L.hd, L.hw, L.sillY, -L.hd+wt)
	b.addBoxMinMax(mgrdsSlotPrimary, -L.hw, L.floorY, -L.hd+wt, -L.hw+wt, L.sillY, L.hd-wt)

	// Right (+X) wainscot segments flanking the doorway.
	if L.doorZ0 > -L.hd+wt+0.02 {
		b.addBoxMinMax(mgrdsSlotPrimary, L.hw-wt, L.floorY, -L.hd+wt, L.hw, L.sillY, L.doorZ0)
	}
	if L.doorZ1 < L.hd-wt-0.02 {
		b.addBoxMinMax(mgrdsSlotPrimary, L.hw-wt, L.floorY, L.doorZ1, L.hw, L.sillY, L.hd-wt)
	}

	// Exterior pass-through counter ledge on front (+Z) at sillY.
	shelfW := math.Min(L.w*0.64, 1.55)
	b.addBoxMinMax(mgrdsSlotTrim, -shelfW*0.5, L.sillY-0.05, L.hd, shelfW*0.5, L.sillY+0.01, L.hd+0.24)
	// Support brackets under counter ledge.
	for _, sx := range []float64{-0.38, 0.38} {
		b.addBox(mgrdsSlotDarkMetal, sx*shelfW, L.sillY-0.13, L.hd+0.10, 0.04, 0.16, 0.18)
	}

	// Style-specific cladding details.
	switch opts.Style {
	case mgrdsStyleModern:
		// Stainless kickplate around base.
		b.addBoxMinMax(mgrdsSlotDarkMetal, -L.hw-0.008, L.floorY, L.hd-0.01, L.hw+0.008, L.floorY+0.12, L.hd+0.008)
		b.addBoxMinMax(mgrdsSlotDarkMetal, -L.hw-0.008, L.floorY, -L.hd-0.008, L.hw+0.008, L.floorY+0.12, -L.hd+0.01)
		b.addBoxMinMax(mgrdsSlotDarkMetal, -L.hw-0.008, L.floorY, -L.hd, -L.hw+0.01, L.floorY+0.12, L.hd)
		// Horizontal extruded aluminum reveal ribs.
		for k := 1; k <= 3; k++ {
			ry := L.floorY + float64(k)*(L.sillY-L.floorY)/4.0
			b.addBoxMinMax(mgrdsSlotTrim, -L.hw-0.006, ry-0.012, L.hd-0.005, L.hw+0.006, ry+0.012, L.hd+0.010)
			b.addBoxMinMax(mgrdsSlotTrim, -L.hw-0.006, ry-0.012, -L.hd-0.010, L.hw+0.006, ry+0.012, -L.hd+0.005)
			b.addBoxMinMax(mgrdsSlotTrim, -L.hw-0.010, ry-0.012, -L.hd, -L.hw+0.005, ry+0.012, L.hd)
		}
		// Intercom / card-reader speaker unit on front right pier.
		b.addBox(mgrdsSlotDarkMetal, L.hw-0.22, L.sillY-0.28, L.hd+0.03, 0.14, 0.20, 0.05)

	case mgrdsStyleMilitary:
		// Corner steel armor gusset plates.
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				b.addBox(mgrdsSlotTrim, sx*(L.hw+0.01), (L.floorY+L.sillY)*0.5, sz*(L.hd+0.01), 0.14, L.sillY-L.floorY, 0.14)
			}
		}
		// Multi-course stacked sandbag parapet wall along front (+Z), left (-X), and back (-Z).
		mgrdsBuildSandbags(b, L, rng)

	case mgrdsStyleVintage:
		// Overlapping horizontal clapboard siding strips around the lower walls.
		courses := 7
		courseH := (L.sillY - L.floorY) / float64(courses)
		for k := 0; k < courses; k++ {
			cy := L.floorY + (float64(k)+0.5)*courseH
			b.addBox(mgrdsSlotPrimary, 0, cy, L.hd+0.012, L.w+0.02, courseH*0.86, 0.022)
			b.addBox(mgrdsSlotPrimary, 0, cy, -L.hd-0.012, L.w+0.02, courseH*0.86, 0.022)
			b.addBox(mgrdsSlotPrimary, -L.hw-0.012, cy, 0, 0.022, courseH*0.86, L.d+0.02)
		}
		// Brass railway crossing plaque on front wainscot.
		b.addBox(mgrdsSlotAccent, 0, (L.floorY+L.sillY)*0.5, L.hd+0.032, math.Min(0.56, L.w*0.30), 0.20, 0.022)
	}
}

func mgrdsBuildSandbags(b *mgrdsBuilder, L mgrdsLayout, rng *mgrdsRNG) {
	bagL := 0.44
	bagH := 0.15
	bagD := 0.24
	rows := 4

	// Front (+Z) sandbag courses.
	for r := 0; r < rows; r++ {
		y := L.curbH + bagH*0.48 + float64(r)*bagH*0.86
		stagger := 0.0
		if r%2 == 1 {
			stagger = bagL * 0.48
		}
		zBase := L.hd + bagD*0.55 - float64(r)*0.012
		span := L.w + 0.36
		nBags := int(math.Floor(span / (bagL * 0.96)))
		if nBags < 2 {
			nBags = 2
		}
		startX := -float64(nBags-1)*bagL*0.48 + stagger*0.5
		for i := 0; i < nBags; i++ {
			x := startX + float64(i)*bagL*0.96
			if math.Abs(x) > L.hw+0.26 {
				continue
			}
			jx := rng.rangeF(-0.015, 0.015)
			jz := rng.rangeF(-0.015, 0.015)
			yaw := rng.rangeF(-0.07, 0.07)
			tf := mgrdsTranslate(x+jx, y, zBase+jz).mul(mgrdsRotY(yaw))
			b.addSandbagT(mgrdsSlotAccent, tf, bagL*rng.rangeF(0.95, 1.04), bagH, bagD)
		}
	}

	// Left (-X) sandbag courses.
	for r := 0; r < rows; r++ {
		y := L.curbH + bagH*0.48 + float64(r)*bagH*0.86
		stagger := 0.0
		if r%2 == 1 {
			stagger = bagL * 0.48
		}
		xBase := -L.hw - bagD*0.55 + float64(r)*0.012
		span := L.d + 0.16
		nBags := int(math.Floor(span / (bagL * 0.96)))
		if nBags < 2 {
			nBags = 2
		}
		startZ := -float64(nBags-1)*bagL*0.48 + stagger*0.5
		for i := 0; i < nBags; i++ {
			z := startZ + float64(i)*bagL*0.96
			if math.Abs(z) > L.hd+0.12 {
				continue
			}
			jx := rng.rangeF(-0.015, 0.015)
			jz := rng.rangeF(-0.015, 0.015)
			yaw := math.Pi*0.5 + rng.rangeF(-0.07, 0.07)
			tf := mgrdsTranslate(xBase+jx, y, z+jz).mul(mgrdsRotY(yaw))
			b.addSandbagT(mgrdsSlotAccent, tf, bagL*rng.rangeF(0.95, 1.04), bagH, bagD)
		}
	}

	// Rear (-Z) lower 3 sandbag courses.
	for r := 0; r < rows-1; r++ {
		y := L.curbH + bagH*0.48 + float64(r)*bagH*0.86
		stagger := 0.0
		if r%2 == 1 {
			stagger = bagL * 0.48
		}
		zBase := -L.hd - bagD*0.55 + float64(r)*0.012
		span := L.w + 0.20
		nBags := int(math.Floor(span / (bagL * 0.96)))
		if nBags < 2 {
			nBags = 2
		}
		startX := -float64(nBags-1)*bagL*0.48 + stagger*0.5
		for i := 0; i < nBags; i++ {
			x := startX + float64(i)*bagL*0.96
			if math.Abs(x) > L.hw+0.16 {
				continue
			}
			jx := rng.rangeF(-0.015, 0.015)
			jz := rng.rangeF(-0.015, 0.015)
			yaw := rng.rangeF(-0.07, 0.07)
			tf := mgrdsTranslate(x+jx, y, zBase+jz).mul(mgrdsRotY(yaw))
			b.addSandbagT(mgrdsSlotAccent, tf, bagL*rng.rangeF(0.95, 1.04), bagH, bagD)
		}
	}
}

func mgrdsBuildWindowsAndDoor(b *mgrdsBuilder, L mgrdsLayout, opts mgrdsOptions) {
	postW := 0.11
	if opts.Style == mgrdsStyleMilitary {
		postW = 0.16
	}
	winH := L.headerY - L.sillY
	winMidY := (L.sillY + L.headerY) * 0.5
	mullW := 0.048
	glassT := 0.016

	// 4 full-height corner posts from floorY to headerY.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			cx := sx * (L.hw - postW*0.5)
			cz := sz * (L.hd - postW*0.5)
			b.addBoxMinMax(mgrdsSlotTrim, cx-postW*0.5, L.floorY, cz-postW*0.5, cx+postW*0.5, L.headerY, cz+postW*0.5)
		}
	}

	// Perimeter window sill rails and header beams on all 4 sides.
	sillT := 0.055
	hdrT := 0.085
	// Front (+Z) & Back (-Z)
	for _, sz := range []float64{-1, 1} {
		cz := sz * (L.hd - L.wallT*0.5)
		b.addBox(mgrdsSlotTrim, 0, L.sillY+sillT*0.5, cz, L.w-postW*1.6, sillT, L.wallT+0.02)
		b.addBox(mgrdsSlotTrim, 0, L.headerY-hdrT*0.5, cz, L.w-postW*1.6, hdrT, L.wallT+0.02)
	}
	// Left (-X)
	b.addBox(mgrdsSlotTrim, -L.hw+L.wallT*0.5, L.sillY+sillT*0.5, 0, L.wallT+0.02, sillT, L.d-postW*1.6)
	b.addBox(mgrdsSlotTrim, -L.hw+L.wallT*0.5, L.headerY-hdrT*0.5, 0, L.wallT+0.02, hdrT, L.d-postW*1.6)
	// Right (+X) header beam spanning over doorway.
	b.addBox(mgrdsSlotTrim, L.hw-L.wallT*0.5, L.headerY-hdrT*0.5, 0, L.wallT+0.02, hdrT, L.d-postW*1.6)

	// --- Front (+Z) 360° observation window with SLIDING PASS WINDOW ---
	frontClearW := L.w - postW*2
	frontZ := L.hd - L.wallT*0.5
	// Upper transom rail across front window.
	transomY := L.headerY - hdrT - winH*0.22
	b.addBox(mgrdsSlotTrim, 0, transomY, frontZ, frontClearW, mullW*0.85, L.wallT*0.75)
	// Top transom glass.
	transomH := (L.headerY - hdrT) - (transomY + mullW*0.42)
	if transomH > 0.04 {
		b.addBox(mgrdsSlotGlass, 0, transomY+mullW*0.42+transomH*0.5, frontZ, frontClearW-0.02, transomH, glassT)
	}

	// Lower sliding pass window zone: sillY+sillT to transomY-mullW*0.42.
	passBotY := L.sillY + sillT
	passTopY := transomY - mullW*0.42
	passH := passTopY - passBotY
	passMidY := (passBotY + passTopY) * 0.5

	// Divide front opening into fixed left pane (-X half) and sliding right sash (+X half).
	paneW := frontClearW * 0.5
	fixedCX := -frontClearW * 0.25
	// Fixed pane mullion & glass (outer track).
	b.addBox(mgrdsSlotGlass, fixedCX, passMidY, frontZ+0.016, paneW-0.03, passH-0.03, glassT)
	b.addBox(mgrdsSlotTrim, 0, passMidY, frontZ+0.016, mullW*0.75, passH, 0.032)

	// Sliding pass window sash (inner track), slides toward -X as opts.Open increases (0..1).
	maxSlide := paneW * 0.86
	slideOffset := -opts.Open * maxSlide
	sashCX := frontClearW*0.25 + slideOffset
	sashZ := frontZ - 0.018
	sashFrameT := 0.036
	// Sash perimeter frame (4 bars).
	b.addBox(mgrdsSlotTrim, sashCX, passBotY+sashFrameT*0.5, sashZ, paneW, sashFrameT, 0.030)
	b.addBox(mgrdsSlotTrim, sashCX, passTopY-sashFrameT*0.5, sashZ, paneW, sashFrameT, 0.030)
	b.addBox(mgrdsSlotTrim, sashCX-paneW*0.5+sashFrameT*0.5, passMidY, sashZ, sashFrameT, passH, 0.030)
	b.addBox(mgrdsSlotTrim, sashCX+paneW*0.5-sashFrameT*0.5, passMidY, sashZ, sashFrameT, passH, 0.030)
	// Sash glass & vertical finger pull handle.
	b.addBox(mgrdsSlotGlass, sashCX, passMidY, sashZ, paneW-sashFrameT*1.8, passH-sashFrameT*1.8, glassT)
	b.addBox(mgrdsSlotDarkMetal, sashCX+paneW*0.5-0.06, passMidY-0.05, sashZ+0.022, 0.024, 0.14, 0.022)

	// --- Back (-Z) observation window with vertical mullions ---
	backZ := -L.hd + L.wallT*0.5
	backClearW := L.w - postW*2
	b.addBox(mgrdsSlotGlass, 0, winMidY, backZ, backClearW-0.02, winH-sillT-hdrT, glassT)
	b.addBox(mgrdsSlotTrim, 0, transomY, backZ, backClearW, mullW*0.85, L.wallT*0.72)
	b.addBox(mgrdsSlotTrim, 0, winMidY, backZ, mullW, winH-sillT-hdrT, L.wallT*0.72)

	// --- Left (-X) observation window with vertical mullion ---
	leftX := -L.hw + L.wallT*0.5
	leftClearD := L.d - postW*2
	b.addBox(mgrdsSlotGlass, leftX, winMidY, 0, glassT, winH-sillT-hdrT, leftClearD-0.02)
	b.addBox(mgrdsSlotTrim, leftX, transomY, 0, L.wallT*0.72, mullW*0.85, leftClearD)
	b.addBox(mgrdsSlotTrim, leftX, winMidY, 0, L.wallT*0.72, mullW, mullW)

	// Military protective exterior steel window security bars on back & left windows.
	if opts.Style == mgrdsStyleMilitary {
		for k := 1; k <= 3; k++ {
			by := L.sillY + sillT + float64(k)*(winH-sillT-hdrT)/4.0
			b.addBox(mgrdsSlotDarkMetal, 0, by, -L.hd-0.015, backClearW, 0.022, 0.022)
			b.addBox(mgrdsSlotDarkMetal, -L.hw-0.015, by, 0, 0.022, 0.022, leftClearD)
		}
	}

	// --- Right (+X) side: jambs, flanking window (if any), and HINGED ENTRANCE DOOR ---
	rightX := L.hw - L.wallT*0.5
	jambT := 0.055
	// Door jamb posts.
	b.addBoxMinMax(mgrdsSlotTrim, rightX-L.wallT*0.5, L.floorY, L.doorZ0-jambT, rightX+L.wallT*0.5, L.doorTopY, L.doorZ0)
	b.addBoxMinMax(mgrdsSlotTrim, rightX-L.wallT*0.5, L.floorY, L.doorZ1, rightX+L.wallT*0.5, L.doorTopY, L.doorZ1+jambT)
	b.addBoxMinMax(mgrdsSlotTrim, rightX-L.wallT*0.5, L.doorTopY, L.doorZ0-jambT, rightX+L.wallT*0.5, L.doorTopY+jambT, L.doorZ1+jambT)
	// Transom glass above door if space remains.
	if L.headerY-hdrT > L.doorTopY+jambT+0.04 {
		b.addBoxMinMax(mgrdsSlotGlass, rightX-glassT*0.5, L.doorTopY+jambT, L.doorZ0, rightX+glassT*0.5, L.headerY-hdrT, L.doorZ1)
	}
	// Narrow side observation window forward of the door (toward +Z).
	if L.hd-postW > L.doorZ1+jambT+0.08 {
		z0 := L.doorZ1 + jambT
		z1 := L.hd - postW
		b.addBoxMinMax(mgrdsSlotTrim, rightX-L.wallT*0.5, L.sillY, z0, rightX+L.wallT*0.5, L.sillY+sillT, z1)
		b.addBoxMinMax(mgrdsSlotGlass, rightX-glassT*0.5, L.sillY+sillT, z0+0.01, rightX+glassT*0.5, L.headerY-hdrT, z1-0.01)
	}

	// Hinged door leaf pivoted at (L.hw, L.floorY, L.doorZ0) swinging outward (+X/+Z).
	doorW := L.doorZ1 - L.doorZ0 - 0.012
	doorH := L.doorTopY - L.floorY - 0.012
	doorThick := 0.052
	swingAngle := opts.Open * (78.0 * math.Pi / 180.0)
	// Pivot at outer right edge at Z = doorZ0; positive Y rotation swings +Z leaf outward toward +X.
	hingeTF := mgrdsTranslate(L.hw, L.floorY+0.006, L.doorZ0+0.006).mul(mgrdsRotY(swingAngle))

	// Door lower solid panel (from 0 to sillY - floorY).
	lowerH := L.sillY - L.floorY
	b.addBoxT(mgrdsSlotPrimary, hingeTF.mul(mgrdsTranslate(-doorThick*0.5, lowerH*0.5, doorW*0.5)), doorThick, lowerH, doorW)
	// Door upper window stiles & rails.
	stileW := 0.085
	upperH := doorH - lowerH
	b.addBoxT(mgrdsSlotTrim, hingeTF.mul(mgrdsTranslate(-doorThick*0.5, lowerH+upperH*0.5, stileW*0.5)), doorThick+0.006, upperH, stileW)
	b.addBoxT(mgrdsSlotTrim, hingeTF.mul(mgrdsTranslate(-doorThick*0.5, lowerH+upperH*0.5, doorW-stileW*0.5)), doorThick+0.006, upperH, stileW)
	b.addBoxT(mgrdsSlotTrim, hingeTF.mul(mgrdsTranslate(-doorThick*0.5, doorH-stileW*0.5, doorW*0.5)), doorThick+0.006, stileW, doorW)
	b.addBoxT(mgrdsSlotTrim, hingeTF.mul(mgrdsTranslate(-doorThick*0.5, lowerH+stileW*0.35, doorW*0.5)), doorThick+0.006, stileW*0.7, doorW)
	// Door upper glass pane.
	if upperH > stileW*2 && doorW > stileW*2 {
		b.addBoxT(mgrdsSlotGlass, hingeTF.mul(mgrdsTranslate(-doorThick*0.5, lowerH+upperH*0.5, doorW*0.5)), glassT, upperH-stileW*1.6, doorW-stileW*1.8)
	}
	// Exterior & interior door lever handles.
	handleY := lowerH + 0.04
	handleZ := doorW - 0.09
	b.addBoxT(mgrdsSlotDarkMetal, hingeTF.mul(mgrdsTranslate(0.032, handleY, handleZ)), 0.05, 0.03, 0.12)
	b.addBoxT(mgrdsSlotDarkMetal, hingeTF.mul(mgrdsTranslate(-doorThick-0.032, handleY, handleZ)), 0.05, 0.03, 0.12)
	// Door hinge knuckles.
	for _, hy := range []float64{0.28, doorH * 0.5, doorH - 0.26} {
		b.addFrustumT(mgrdsSlotDarkMetal, mgrdsTranslate(L.hw+0.012, L.floorY+hy, L.doorZ0+0.012), 0.016, 0.016, 0.09, 10, true, true)
	}
}

func mgrdsBuildInterior(b *mgrdsBuilder, L mgrdsLayout, opts mgrdsOptions, rng *mgrdsRNG) {
	// Interior front guard desk against +Z wall, spanning nearly the full interior width.
	deskTopY := L.sillY - 0.14
	deskT := 0.045
	deskD := math.Min(0.56, L.d*0.34)
	deskW := L.w - L.wallT*2 - 0.08
	deskZ1 := L.hd - L.wallT - 0.01
	deskZ0 := deskZ1 - deskD

	// Desk top slab.
	b.addBoxMinMax(mgrdsSlotInterior, -deskW*0.5, deskTopY-deskT, deskZ0, deskW*0.5, deskTopY, deskZ1)
	// Left drawer pedestal cabinet under desk.
	pedW := math.Min(0.42, deskW*0.30)
	b.addBoxMinMax(mgrdsSlotInterior, -deskW*0.5+0.02, L.floorY, deskZ0+0.03, -deskW*0.5+0.02+pedW, deskTopY-deskT, deskZ1-0.02)
	// Drawer pulls.
	for k := 0; k < 3; k++ {
		dy := L.floorY + 0.14 + float64(k)*0.22
		if dy < deskTopY-0.10 {
			b.addBox(mgrdsSlotDarkMetal, -deskW*0.5+0.02+pedW*0.5, dy, deskZ0+0.015, 0.12, 0.02, 0.025)
		}
	}
	// Right desk support leg.
	b.addBoxMinMax(mgrdsSlotDarkMetal, deskW*0.5-0.06, L.floorY, deskZ0+0.04, deskW*0.5-0.02, deskTopY-deskT, deskZ1-0.04)

	// Desk props: security monitor / console + keyboard / logbook.
	monX := -deskW*0.26 + rng.rangeF(-0.04, 0.04)
	monZ := deskZ1 - 0.16
	b.addBox(mgrdsSlotDarkMetal, monX, deskTopY+0.015, monZ, 0.16, 0.025, 0.12)
	b.addBox(mgrdsSlotDarkMetal, monX, deskTopY+0.11, monZ+0.02, 0.04, 0.18, 0.04)
	b.addBox(mgrdsSlotDarkMetal, monX, deskTopY+0.24, monZ, 0.38, 0.24, 0.035)
	if opts.Lit {
		b.addBox(mgrdsSlotBeaconEmissive, monX, deskTopY+0.24, monZ-0.020, 0.34, 0.20, 0.008)
	} else {
		b.addBox(mgrdsSlotGlass, monX, deskTopY+0.24, monZ-0.020, 0.34, 0.20, 0.008)
	}
	// Control console / clipboard on right side of desk.
	b.addBox(mgrdsSlotDarkMetal, deskW*0.22, deskTopY+0.02, deskZ0+deskD*0.48, 0.28, 0.035, 0.16)

	// Guard stool positioned behind desk facing +Z.
	stoolX := rng.rangeF(-0.10, 0.10)
	stoolZ := deskZ0 - 0.34
	if stoolZ < -L.hd+L.wallT+0.24 {
		stoolZ = -L.hd + L.wallT + 0.24
	}
	seatY := L.floorY + 0.56
	if opts.Style == mgrdsStyleVintage {
		// 4-legged wooden watchman stool.
		b.addCylinder(mgrdsSlotInterior, stoolX, seatY, stoolZ, 0.19, 0.045, 16)
		for k := 0; k < 4; k++ {
			a := float64(k)*math.Pi*0.5 + math.Pi*0.25
			lx := stoolX + math.Cos(a)*0.13
			lz := stoolZ + math.Sin(a)*0.13
			b.addCylinder(mgrdsSlotInterior, lx, L.floorY+(seatY-L.floorY)*0.5, lz, 0.022, seatY-L.floorY, 8)
		}
		// Footrest rung ring.
		b.addCylinder(mgrdsSlotDarkMetal, stoolX, L.floorY+0.20, stoolZ, 0.15, 0.022, 12)
	} else {
		// Swivel guard chair/stool with 5-star base & backrest.
		b.addCylinder(mgrdsSlotDarkMetal, stoolX, L.floorY+0.28, stoolZ, 0.028, 0.52, 12)
		for k := 0; k < 5; k++ {
			a := float64(k) * 2 * math.Pi / 5.0
			tf := mgrdsTranslate(stoolX, L.floorY+0.05, stoolZ).mul(mgrdsRotY(a)).mul(mgrdsTranslate(0.14, 0, 0))
			b.addBoxT(mgrdsSlotDarkMetal, tf, 0.26, 0.035, 0.038)
		}
		b.addCylinder(mgrdsSlotDarkMetal, stoolX, seatY, stoolZ, 0.20, 0.055, 16)
		// Low lumbar backrest.
		b.addBox(mgrdsSlotDarkMetal, stoolX, seatY+0.14, stoolZ-0.19, 0.04, 0.24, 0.03)
		b.addBox(mgrdsSlotDarkMetal, stoolX, seatY+0.26, stoolZ-0.19, 0.30, 0.14, 0.04)
	}

	// Interior ceiling light fixture.
	ceilY := L.headerY - 0.02
	if opts.Style == mgrdsStyleVintage {
		b.addCylinder(mgrdsSlotDarkMetal, 0, ceilY-0.10, 0, 0.015, 0.18, 8)
		b.addFrustumT(mgrdsSlotDarkMetal, mgrdsTranslate(0, ceilY-0.18, 0), 0.14, 0.04, 0.07, 14, false, true)
		b.addCylinder(mgrdsSlotLampEmissive, 0, ceilY-0.23, 0, 0.055, 0.07, 12)
	} else {
		// Recessed LED/fluorescent ceiling light box.
		b.addBox(mgrdsSlotDarkMetal, 0, ceilY-0.02, 0, math.Min(0.85, L.w*0.42), 0.04, 0.22)
		b.addBox(mgrdsSlotLampEmissive, 0, ceilY-0.042, 0, math.Min(0.78, L.w*0.38), 0.014, 0.16)
	}
}

func mgrdsBuildRoofAndFixtures(b *mgrdsBuilder, L mgrdsLayout, opts mgrdsOptions, rng *mgrdsRNG) {
	switch opts.Style {
	case mgrdsStyleModern:
		mgrdsBuildModernRoof(b, L, opts, rng)
	case mgrdsStyleMilitary:
		mgrdsBuildMilitaryRoof(b, L, opts, rng)
	case mgrdsStyleVintage:
		mgrdsBuildVintageRoof(b, L, opts, rng)
	}
}

func mgrdsBuildModernRoof(b *mgrdsBuilder, L mgrdsLayout, opts mgrdsOptions, rng *mgrdsRNG) {
	ov := 0.36
	rw := L.w + ov*2
	rd := L.d + ov*2
	fasciaH := L.roofTopY - L.headerY

	// Cantilevered overhanging fascia deck.
	b.addBoxMinMax(mgrdsSlotRoof, -rw*0.5, L.headerY, -rd*0.5, rw*0.5, L.roofTopY, rd*0.5)
	// Crisp anodized top drip coping trim around perimeter.
	b.addBoxMinMax(mgrdsSlotPrimary, -rw*0.5-0.015, L.roofTopY-0.045, -rd*0.5-0.015, rw*0.5+0.015, L.roofTopY+0.015, rd*0.5+0.015)

	// Glowing exterior LED soffit downlights & front fascia status strip.
	for _, sx := range []float64{-0.32, 0.32} {
		b.addCylinder(mgrdsSlotLampEmissive, sx*L.w, L.headerY-0.008, L.hd+ov*0.5, 0.055, 0.016, 12)
		b.addCylinder(mgrdsSlotLampEmissive, sx*L.w, L.headerY-0.008, -L.hd-ov*0.5, 0.055, 0.016, 12)
	}
	b.addBox(mgrdsSlotLampEmissive, 0, L.headerY+fasciaH*0.5, rd*0.5+0.008, rw*0.86, 0.026, 0.014)

	// Rooftop AC condenser unit.
	acW := math.Min(0.86, L.w*0.38)
	acD := math.Min(0.68, L.d*0.36)
	acH := 0.44
	acX := -L.hw*0.26 + rng.rangeF(-0.05, 0.05)
	acZ := -L.hd*0.14 + rng.rangeF(-0.05, 0.05)
	acBaseY := L.roofTopY + 0.015
	// Mounting rubber rails.
	b.addBox(mgrdsSlotDarkMetal, acX, acBaseY+0.02, acZ-acD*0.35, acW+0.06, 0.04, 0.05)
	b.addBox(mgrdsSlotDarkMetal, acX, acBaseY+0.02, acZ+acD*0.35, acW+0.06, 0.04, 0.05)
	// AC cabinet housing.
	b.addBoxMinMax(mgrdsSlotPrimary, acX-acW*0.5, acBaseY+0.04, acZ-acD*0.5, acX+acW*0.5, acBaseY+0.04+acH, acZ+acD*0.5)
	// Top circular fan shroud & blades.
	fanY := acBaseY + 0.04 + acH
	fanR := math.Min(acW, acD) * 0.34
	b.addCylinder(mgrdsSlotDarkMetal, acX, fanY+0.025, acZ, fanR, 0.05, 18)
	b.addCylinder(mgrdsSlotTrim, acX, fanY+0.055, acZ, fanR*0.24, 0.025, 12)
	for k := 0; k < 4; k++ {
		a := float64(k)*math.Pi*0.5 + rng.rangeF(0, 0.4)
		tf := mgrdsTranslate(acX, fanY+0.048, acZ).mul(mgrdsRotY(a)).mul(mgrdsRotX(0.25))
		b.addBoxT(mgrdsSlotDarkMetal, tf, fanR*1.65, 0.012, 0.065)
	}
	// Side louver vents on AC unit.
	for k := 0; k < 4; k++ {
		ly := acBaseY + 0.12 + float64(k)*0.08
		b.addBox(mgrdsSlotDarkMetal, acX, ly, acZ+acD*0.5+0.008, acW*0.76, 0.024, 0.016)
	}

	// Rooftop amber status beacon & dome security camera.
	bcnX := L.hw * 0.42
	bcnZ := L.hd * 0.34
	b.addCylinder(mgrdsSlotDarkMetal, bcnX, acBaseY+0.04, bcnZ, 0.065, 0.08, 12)
	b.addCylinder(mgrdsSlotBeaconEmissive, bcnX, acBaseY+0.13, bcnZ, 0.055, 0.11, 14)
	b.addFrustumT(mgrdsSlotBeaconEmissive, mgrdsTranslate(bcnX, acBaseY+0.20, bcnZ), 0.055, 0.01, 0.035, 14, false, true)
}

func mgrdsBuildMilitaryRoof(b *mgrdsBuilder, L mgrdsLayout, opts mgrdsOptions, rng *mgrdsRNG) {
	ov := 0.32
	rw := L.w + ov*2
	rd := L.d + ov*2
	slabH := L.roofTopY - L.headerY

	// Heavy cantilevered concrete blast roof slab.
	b.addBoxMinMax(mgrdsSlotRoof, -rw*0.5, L.headerY, -rd*0.5, rw*0.5, L.headerY+slabH*0.65, rd*0.5)
	// Upper slightly inset armored concrete cap.
	b.addBoxMinMax(mgrdsSlotRoof, -rw*0.5+0.06, L.headerY+slabH*0.65, -rd*0.5+0.06, rw*0.5-0.06, L.roofTopY, rd*0.5-0.06)
	// Steel perimeter drip-edge fascia band.
	b.addBoxMinMax(mgrdsSlotTrim, -rw*0.5-0.012, L.headerY, -rd*0.5-0.012, rw*0.5+0.012, L.headerY+0.07, rd*0.5+0.012)

	// Exterior armored soffit lamp over front pass window.
	b.addBox(mgrdsSlotDarkMetal, 0, L.headerY-0.035, L.hd+ov*0.48, 0.24, 0.05, 0.16)
	b.addBox(mgrdsSlotLampEmissive, 0, L.headerY-0.064, L.hd+ov*0.48, 0.18, 0.016, 0.11)

	// Rooftop swiveling searchlight turret.
	slX := -L.hw * 0.12
	slZ := L.hd * 0.18
	baseY := L.roofTopY
	yaw := rng.rangeF(-0.45, 0.45)
	pitch := rng.rangeF(-0.18, -0.05)

	// Turret mounting base & yoke.
	b.addCylinder(mgrdsSlotDarkMetal, slX, baseY+0.06, slZ, 0.18, 0.12, 16)
	yokeTF := mgrdsTranslate(slX, baseY+0.12, slZ).mul(mgrdsRotY(yaw))
	b.addBoxT(mgrdsSlotTrim, yokeTF.mul(mgrdsTranslate(0, 0.04, 0)), 0.34, 0.05, 0.08)
	b.addBoxT(mgrdsSlotTrim, yokeTF.mul(mgrdsTranslate(-0.16, 0.22, 0)), 0.045, 0.36, 0.07)
	b.addBoxT(mgrdsSlotTrim, yokeTF.mul(mgrdsTranslate(0.16, 0.22, 0)), 0.045, 0.36, 0.07)

	// Searchlight drum aimed forward (+Z) with pitch.
	drumTF := yokeTF.mul(mgrdsTranslate(0, 0.34, 0)).mul(mgrdsRotX(math.Pi*0.5 + pitch))
	b.addFrustumT(mgrdsSlotTrim, drumTF, 0.15, 0.18, 0.34, 18, true, true)
	// Rear cooling cap.
	b.addFrustumT(mgrdsSlotDarkMetal, drumTF.mul(mgrdsTranslate(0, -0.20, 0)), 0.11, 0.15, 0.07, 16, true, false)
	// Front glowing reflector lens.
	b.addFrustumT(mgrdsSlotLampEmissive, drumTF.mul(mgrdsTranslate(0, 0.175, 0)), 0.165, 0.165, 0.025, 18, false, true)

	// Whip radio communication antenna on rear-left corner.
	antX := -L.hw * 0.62
	antZ := -L.hd * 0.52
	b.addCylinder(mgrdsSlotDarkMetal, antX, baseY+0.06, antZ, 0.055, 0.12, 10)
	b.addFrustumT(mgrdsSlotDarkMetal, mgrdsTranslate(antX, baseY+0.68, antZ), 0.016, 0.005, 1.15, 8, false, true)

	// Red checkpoint warning beacon on front-right roof corner.
	bcnX := L.hw * 0.56
	bcnZ := L.hd * 0.44
	b.addCylinder(mgrdsSlotDarkMetal, bcnX, baseY+0.05, bcnZ, 0.06, 0.10, 12)
	b.addCylinder(mgrdsSlotBeaconEmissive, bcnX, baseY+0.15, bcnZ, 0.055, 0.12, 14)
}

func mgrdsBuildVintageRoof(b *mgrdsBuilder, L mgrdsLayout, opts mgrdsOptions, rng *mgrdsRNG) {
	ovX := 0.34
	ovZ := 0.36
	rw := L.w + ovX*2
	halfZ := L.hd + ovZ
	ridgeY := L.roofTopY
	eaveY := L.headerY
	rise := ridgeY - eaveY
	slopeLen := math.Hypot(halfZ, rise)
	slopeAngle := math.Atan2(rise, halfZ)
	roofThick := 0.07

	// Gable end triangles at -X and +X walls.
	b.addGableTriangle(mgrdsSlotPrimary, -L.hw+L.wallT*0.5, eaveY, ridgeY-0.02, L.hd, L.wallT)
	b.addGableTriangle(mgrdsSlotPrimary, L.hw-L.wallT*0.5, eaveY, ridgeY-0.02, L.hd, L.wallT)

	// Front (+Z) and Back (-Z) pitched roof slopes.
	midY := (eaveY + ridgeY) * 0.5
	tfFront := mgrdsTranslate(0, midY, halfZ*0.5).mul(mgrdsRotX(slopeAngle))
	b.addBoxT(mgrdsSlotRoof, tfFront, rw, roofThick, slopeLen+0.06)
	tfBack := mgrdsTranslate(0, midY, -halfZ*0.5).mul(mgrdsRotX(-slopeAngle))
	b.addBoxT(mgrdsSlotRoof, tfBack, rw, roofThick, slopeLen+0.06)

	// Ridge cap beam running along X.
	b.addBox(mgrdsSlotTrim, 0, ridgeY+0.02, 0, rw+0.04, 0.07, 0.14)

	// Exposed timber rafter tails under eaves.
	nRafters := 5
	for i := 0; i < nRafters; i++ {
		rx := -L.hw + float64(i)*L.w/float64(nRafters-1)
		b.addBox(mgrdsSlotTrim, rx, eaveY-0.02, L.hd+ovZ*0.5, 0.055, 0.08, ovZ)
		b.addBox(mgrdsSlotTrim, rx, eaveY-0.02, -L.hd-ovZ*0.5, 0.055, 0.08, ovZ)
	}

	// Cast-iron stovepipe chimney with conical rain cap on back-left slope.
	chimX := -L.hw*0.42 + rng.rangeF(-0.04, 0.04)
	chimZ := -L.hd * 0.34
	chimBaseY := eaveY + rise*0.55
	chimH := 0.72
	b.addCylinder(mgrdsSlotDarkMetal, chimX, chimBaseY+chimH*0.5, chimZ, 0.075, chimH, 14)
	b.addCylinder(mgrdsSlotDarkMetal, chimX, chimBaseY+chimH+0.04, chimZ, 0.02, 0.08, 8)
	b.addFrustumT(mgrdsSlotDarkMetal, mgrdsTranslate(chimX, chimBaseY+chimH+0.10, chimZ), 0.14, 0.015, 0.08, 14, true, true)

	// Hanging exterior railway crossing lantern over the front pass window.
	lanZ := L.hd + 0.24
	lanY := L.headerY - 0.14
	b.addBox(mgrdsSlotDarkMetal, 0, L.headerY-0.02, L.hd+0.12, 0.04, 0.04, 0.26)
	b.addCylinder(mgrdsSlotDarkMetal, 0, lanY+0.10, lanZ, 0.075, 0.04, 12)
	b.addCylinder(mgrdsSlotBeaconEmissive, 0, lanY, lanZ, 0.06, 0.15, 12)
	b.addCylinder(mgrdsSlotDarkMetal, 0, lanY-0.09, lanZ, 0.075, 0.03, 12)
}

// -----------------------------------------------------------------------------
// Tangents, scene assembly, and GLB export
// -----------------------------------------------------------------------------

func mgrdsComputeTangents(mesh *render3d.Mesh) {
	if n := len(mesh.Positions); n > 0 && len(mesh.Normals) == n && len(mesh.UVs) == n && scenemesh.MikkTSpaceTangents(mesh) == nil {
		return
	}
	n := len(mesh.Positions)
	if n == 0 || len(mesh.UVs) != n || len(mesh.Normals) != n {
		return
	}
	tan1 := make([]math3d.Vec3, n)
	tan2 := make([]math3d.Vec3, n)
	for i := 0; i+2 < len(mesh.Indices); i += 3 {
		i0, i1, i2 := mesh.Indices[i], mesh.Indices[i+1], mesh.Indices[i+2]
		p0, p1, p2 := mesh.Positions[i0], mesh.Positions[i1], mesh.Positions[i2]
		w0, w1, w2 := mesh.UVs[i0], mesh.UVs[i1], mesh.UVs[i2]

		x1, y1, z1 := p1.X-p0.X, p1.Y-p0.Y, p1.Z-p0.Z
		x2, y2, z2 := p2.X-p0.X, p2.Y-p0.Y, p2.Z-p0.Z
		s1, t1 := w1.X-w0.X, w1.Y-w0.Y
		s2, t2 := w2.X-w0.X, w2.Y-w0.Y

		det := s1*t2 - s2*t1
		if math.Abs(float64(det)) < 1e-8 {
			continue
		}
		r := 1.0 / det
		sdir := math3d.Vec3{X: (t2*x1 - t1*x2) * r, Y: (t2*y1 - t1*y2) * r, Z: (t2*z1 - t1*z2) * r}
		tdir := math3d.Vec3{X: (s1*x2 - s2*x1) * r, Y: (s1*y2 - s2*y1) * r, Z: (s1*z2 - s2*z1) * r}

		tan1[i0] = tan1[i0].Add(sdir)
		tan1[i1] = tan1[i1].Add(sdir)
		tan1[i2] = tan1[i2].Add(sdir)
		tan2[i0] = tan2[i0].Add(tdir)
		tan2[i1] = tan2[i1].Add(tdir)
		tan2[i2] = tan2[i2].Add(tdir)
	}

	tangents := make([]math3d.Vec4, n)
	for i := 0; i < n; i++ {
		nrm := mesh.Normals[i]
		t := tan1[i]
		dot := nrm.X*t.X + nrm.Y*t.Y + nrm.Z*t.Z
		ortho := math3d.Vec3{X: t.X - nrm.X*dot, Y: t.Y - nrm.Y*dot, Z: t.Z - nrm.Z*dot}
		l := math.Sqrt(float64(ortho.X*ortho.X + ortho.Y*ortho.Y + ortho.Z*ortho.Z))
		if l < 1e-6 {
			// Fallback orthogonal tangent.
			ref := math3d.Vec3{X: 1, Y: 0, Z: 0}
			if math.Abs(float64(nrm.X)) > 0.9 {
				ref = math3d.Vec3{X: 0, Y: 0, Z: 1}
			}
			ortho = math3d.Vec3{
				X: nrm.Y*ref.Z - nrm.Z*ref.Y,
				Y: nrm.Z*ref.X - nrm.X*ref.Z,
				Z: nrm.X*ref.Y - nrm.Y*ref.X,
			}
			l = math.Sqrt(float64(ortho.X*ortho.X + ortho.Y*ortho.Y + ortho.Z*ortho.Z))
		}
		if l > 1e-8 {
			inv := float32(1.0 / l)
			ortho = math3d.Vec3{X: ortho.X * inv, Y: ortho.Y * inv, Z: ortho.Z * inv}
		} else {
			ortho = math3d.Vec3{X: 1, Y: 0, Z: 0}
		}
		cross := math3d.Vec3{
			X: nrm.Y*t.Z - nrm.Z*t.Y,
			Y: nrm.Z*t.X - nrm.X*t.Z,
			Z: nrm.X*t.Y - nrm.Y*t.X,
		}
		w := float32(1.0)
		if cross.X*tan2[i].X+cross.Y*tan2[i].Y+cross.Z*tan2[i].Z < 0 {
			w = -1.0
		}
		tangents[i] = math3d.Vec4{X: ortho.X, Y: ortho.Y, Z: ortho.Z, W: w}
	}
	mesh.Tangents = tangents
}

func mgrdsBuildScene(opts mgrdsOptions) (*scenemodel.Built, mgrdsReport, error) {
	cfg, err := mgrdsNormalizeOptions(opts)
	if err != nil {
		return nil, mgrdsReport{}, err
	}

	rng := mgrdsNewRNG(cfg.Seed)
	L := mgrdsComputeLayout(cfg)
	b := mgrdsNewBuilder()

	mgrdsBuildPlinth(b, L, cfg)
	mgrdsBuildLowerWalls(b, L, cfg, rng)
	mgrdsBuildWindowsAndDoor(b, L, cfg)
	mgrdsBuildInterior(b, L, cfg, rng)
	mgrdsBuildRoofAndFixtures(b, L, cfg, rng)

	pal := mgrdsSelectPalette(cfg.Style, cfg.Material)
	var lampGlow, beaconGlow math3d.Vec3
	if cfg.Lit {
		lampGlow = math3d.Vec3{X: pal.lampGlow[0], Y: pal.lampGlow[1], Z: pal.lampGlow[2]}
		beaconGlow = math3d.Vec3{X: pal.beaconGlow[0], Y: pal.beaconGlow[1], Z: pal.beaconGlow[2]}
	}

	slotSpecs := [mgrdsSlotCount]scenemodel.Material{
		mgrdsSlotPrimary: {
			Name:      pal.primaryName,
			BaseColor: math3d.Vec4{X: pal.primary[0], Y: pal.primary[1], Z: pal.primary[2], W: 1},
			Roughness: pal.primaryR,
			Metallic:  pal.primaryM,
			AlphaMode: render3d.AlphaOpaque,
		},
		mgrdsSlotTrim: {
			Name:      pal.trimName,
			BaseColor: math3d.Vec4{X: pal.trim[0], Y: pal.trim[1], Z: pal.trim[2], W: 1},
			Roughness: pal.trimR,
			Metallic:  pal.trimM,
			AlphaMode: render3d.AlphaOpaque,
		},
		mgrdsSlotDarkMetal: {
			Name:      pal.darkName,
			BaseColor: math3d.Vec4{X: pal.dark[0], Y: pal.dark[1], Z: pal.dark[2], W: 1},
			Roughness: pal.darkR,
			Metallic:  pal.darkM,
			AlphaMode: render3d.AlphaOpaque,
		},
		mgrdsSlotPlinth: {
			Name:      pal.plinthName,
			BaseColor: math3d.Vec4{X: pal.plinth[0], Y: pal.plinth[1], Z: pal.plinth[2], W: 1},
			Roughness: pal.plinthR,
			Metallic:  pal.plinthM,
			AlphaMode: render3d.AlphaOpaque,
		},
		mgrdsSlotRoof: {
			Name:      pal.roofName,
			BaseColor: math3d.Vec4{X: pal.roof[0], Y: pal.roof[1], Z: pal.roof[2], W: 1},
			Roughness: pal.roofR,
			Metallic:  pal.roofM,
			AlphaMode: render3d.AlphaOpaque,
		},
		mgrdsSlotAccent: {
			Name:      pal.accentName,
			BaseColor: math3d.Vec4{X: pal.accent[0], Y: pal.accent[1], Z: pal.accent[2], W: 1},
			Roughness: pal.accentR,
			Metallic:  pal.accentM,
			AlphaMode: render3d.AlphaOpaque,
		},
		mgrdsSlotInterior: {
			Name:      pal.interiorName,
			BaseColor: math3d.Vec4{X: pal.interior[0], Y: pal.interior[1], Z: pal.interior[2], W: 1},
			Roughness: pal.interiorR,
			Metallic:  pal.interiorM,
			AlphaMode: render3d.AlphaOpaque,
		},
		mgrdsSlotGlass: {
			Name:      pal.glassName,
			BaseColor: math3d.Vec4{X: pal.glass[0], Y: pal.glass[1], Z: pal.glass[2], W: pal.glassAlpha},
			Roughness: 0.08,
			Metallic:  0.05,
			AlphaMode: render3d.AlphaBlend,
		},
		mgrdsSlotLampEmissive: {
			Name:      pal.lampName,
			BaseColor: math3d.Vec4{X: pal.lampBase[0], Y: pal.lampBase[1], Z: pal.lampBase[2], W: 1},
			Emissive:  lampGlow,
			Roughness: 0.18,
			Metallic:  0.0,
			AlphaMode: render3d.AlphaOpaque,
		},
		mgrdsSlotBeaconEmissive: {
			Name:      pal.beaconName,
			BaseColor: math3d.Vec4{X: pal.beaconBase[0], Y: pal.beaconBase[1], Z: pal.beaconBase[2], W: 1},
			Emissive:  beaconGlow,
			Roughness: 0.20,
			Metallic:  0.0,
			AlphaMode: render3d.AlphaOpaque,
		},
	}

	parts := make([]scenemodel.Part, 0, mgrdsSlotCount)
	matNames := make([]string, 0, mgrdsSlotCount)
	matNameMap := make(map[uint32]string, mgrdsSlotCount)
	hasUVs := true
	hasTangents := true
	hasEmissive := false

	for s := mgrdsSlot(0); s < mgrdsSlotCount; s++ {
		sub := b.slots[s]
		if len(sub.positions) == 0 || len(sub.indices) == 0 {
			continue
		}
		mesh := sceneuvupright.Mesh(render3d.Mesh{
			Positions: sub.positions,
			Normals:   sub.normals,
			UVs:       sub.uvs,
			Indices:   sub.indices,
		})
		if len(mesh.UVs) != len(mesh.Positions) {
			hasUVs = false
		}
		mgrdsComputeTangents(&mesh)
		if len(mesh.Tangents) != len(mesh.Positions) {
			hasTangents = false
		}

		id := uint32(len(parts))
		mat := slotSpecs[s]
		if mat.Emissive.X > 0 || mat.Emissive.Y > 0 || mat.Emissive.Z > 0 {
			hasEmissive = true
		}
		parts = append(parts, scenemodel.Part{
			Mesh:       mesh,
			MeshID:     id,
			MaterialID: id,
			Material:   mat,
		})
		matNames = append(matNames, mat.Name)
		matNameMap[id] = mat.Name
	}

	nodeName := "mesh_guardshack_" + cfg.Style
	root := scene3d.NewNode("main")
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, mgrdsReport{}, err
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{nodeName: node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: nodeName,
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}
	scenelod.NameMaterials(built, matNameMap)

	totalVerts := 0
	totalTris := 0
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, p := range parts {
		totalVerts += len(p.Mesh.Positions)
		totalTris += len(p.Mesh.Indices) / 3
		for _, v := range p.Mesh.Positions {
			x, y, z := float64(v.X), float64(v.Y), float64(v.Z)
			if x < bMin[0] {
				bMin[0] = x
			}
			if y < bMin[1] {
				bMin[1] = y
			}
			if z < bMin[2] {
				bMin[2] = z
			}
			if x > bMax[0] {
				bMax[0] = x
			}
			if y > bMax[1] {
				bMax[1] = y
			}
			if z > bMax[2] {
				bMax[2] = z
			}
		}
	}
	if totalVerts == 0 {
		bMin = [3]float64{}
		bMax = [3]float64{}
	}

	rep := mgrdsReport{
		Style:       cfg.Style,
		Material:    cfg.Material,
		Width:       cfg.Width,
		Depth:       cfg.Depth,
		Height:      cfg.Height,
		Open:        cfg.Open,
		Lit:         cfg.Lit,
		HasEmissive: hasEmissive,
		HasUVs:      hasUVs,
		HasTangents: hasTangents,
		Seed:        cfg.Seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		Materials:   matNames,
		BoundsMin:   mgrdsCleanVec3(bMin),
		BoundsMax:   mgrdsCleanVec3(bMax),
	}
	return built, rep, nil
}

func mgrdsCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-6 {
			v[i] = 0
		} else {
			v[i] = math.Round(v[i]*1e4) / 1e4
		}
	}
	return v
}

func mgrdsWriteGLB(outPath string, opts mgrdsOptions) (mgrdsReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mgrdsReport{}, errors.New("gen mesh guardshack: output path is required")
	}

	built, rep, err := mgrdsBuildScene(opts)
	if err != nil {
		return mgrdsReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mgrdsReport{}, fmt.Errorf("gen mesh guardshack: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mgrdsReport{}, fmt.Errorf("gen mesh guardshack: mkdir: %w", err)
	}
	if err := os.WriteFile(outPath, glbBytes, 0o644); err != nil {
		return mgrdsReport{}, fmt.Errorf("gen mesh guardshack: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}
