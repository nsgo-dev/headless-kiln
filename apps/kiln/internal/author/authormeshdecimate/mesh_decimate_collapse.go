package authormeshdecimate

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshchair"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo/core"
)

// Blender Decimate modifier Collapse options layered on the geometric QEM of mesh_decimate.go. Every option is off by default, and with all of them off mdcmDecimateMesh never builds this state, so its output stays byte-identical.

const (
	mdcmMaxVGroupFactor = 1000.0
	// mdcmSymTol is how far a vertex may sit from its mirror image, or from the mirror plane, and still pair.
	mdcmSymTol = 2.0 / mdcmWeldScale
)

func mdcmNormalizeCollapseOptions(o *MeshDecimateOptions) error {
	o.Symmetry = strings.ToLower(strings.TrimSpace(o.Symmetry))
	switch o.Symmetry {
	case "", "x", "y", "z":
	default:
		return fmt.Errorf("meshdecimate: symmetry %q must be x, y or z", o.Symmetry)
	}
	if _, err := authormeshchair.MdefParseVGroup(o.VGroup); err != nil {
		return fmt.Errorf("meshdecimate: vgroup %q must be joint:<name> or color:r|g|b|a", o.VGroup)
	}
	if !mdcmIsFiniteFloat(o.VGroupFactor) || o.VGroupFactor < 0 || o.VGroupFactor > mdcmMaxVGroupFactor {
		return fmt.Errorf("meshdecimate: vgroup-factor must be in [0, %g], got %v", mdcmMaxVGroupFactor, o.VGroupFactor)
	}
	if !mdcmIsFiniteFloat(o.AttrWeight) || o.AttrWeight < 0 {
		return fmt.Errorf("meshdecimate: attr-weight must be finite and >= 0, got %v", o.AttrWeight)
	}
	if o.AllowSeams && o.AttrWeight == 0 {
		return fmt.Errorf("meshdecimate: allow-seams needs attr-weight > 0")
	}
	return nil
}

// mdcmExt is the per-mesh input of the Collapse options.
type mdcmExt struct {
	axis       int       // symmetry axis, -1 for none
	weights    []float64 // vertex group weight per mesh vertex, nil without a vertex group
	vgFactor   float64
	attrWeight float64
	lockSeams  bool
	border     []bool // vertex shares its position with another part, nil when none do
	locked     int    // seam and border vertices locked, filled by the decimation
}

type mdcmExts struct {
	parts []*mdcmExt
	lods  [][]*mdcmExt
}

func (e mdcmExts) Part(i int) *mdcmExt {
	if e.parts == nil {
		return nil
	}
	return e.parts[i]
}

func (e mdcmExts) lod(i, li int) *mdcmExt {
	if e.lods == nil || li >= len(e.lods[i]) {
		return nil
	}
	return e.lods[i][li]
}

func mdcmBuildExts(parts []mdcmPartRef, opts MeshDecimateOptions) (mdcmExts, error) {
	if opts.Symmetry == "" && opts.VGroup == "" && opts.AttrWeight == 0 && !opts.LockPartBorders {
		return mdcmExts{}, nil
	}
	vg, _ := authormeshchair.MdefParseVGroup(opts.VGroup)
	if vg != nil && vg.Comp < 0 {
		found := false
		for _, ref := range parts {
			if ref.d.Skin == nil {
				continue
			}
			for _, j := range ref.d.Skin.Joints {
				if j != nil && j.Name == vg.Joint {
					found = true
				}
			}
		}
		if !found {
			return mdcmExts{}, fmt.Errorf("meshdecimate: vgroup %s: no visible skin has a joint named %q", opts.VGroup, vg.Joint)
		}
	}
	axis := strings.Index("xyz", opts.Symmetry)
	if opts.Symmetry == "" {
		axis = -1
	}
	lockSeams := opts.AttrWeight > 0 && !opts.AllowSeams

	// Part (material) borders: world positions that more than one part has a vertex at.
	var shared map[mdcmPosKey]bool
	worldKey := func(ref mdcmPartRef, p math3d.Vec3) mdcmPosKey {
		if !ref.isIdent {
			p = ref.wm.TransformPoint(p)
		}
		return mdcmQuantizePos(float64(p.X), float64(p.Y), float64(p.Z))
	}
	if (lockSeams || opts.LockPartBorders) && len(parts) > 1 {
		owner := map[mdcmPosKey]int{}
		shared = map[mdcmPosKey]bool{}
		for i, ref := range parts {
			for _, p := range ref.part.Mesh.Positions {
				k := worldKey(ref, p)
				if o, ok := owner[k]; !ok {
					owner[k] = i
				} else if o != i {
					shared[k] = true
				}
			}
		}
	}

	build := func(ref mdcmPartRef, mesh *render3d.Mesh, colors []math3d.Vec4, mp authormeshchair.MdefPart) *mdcmExt {
		e := &mdcmExt{axis: axis, vgFactor: opts.VGroupFactor, attrWeight: opts.AttrWeight, lockSeams: lockSeams}
		if vg != nil {
			mp.Mesh, mp.Colors = mesh, colors
			w, _ := authormeshchair.MdefVGroupWeights(mp, vg)
			if opts.InvertVGroup {
				for i := range w {
					w[i] = 1 - w[i]
				}
			}
			e.weights = w
		}
		if len(shared) > 0 {
			e.border = make([]bool, len(mesh.Positions))
			for i, p := range mesh.Positions {
				e.border[i] = shared[worldKey(ref, p)]
			}
		}
		return e
	}

	out := mdcmExts{parts: make([]*mdcmExt, len(parts)), lods: make([][]*mdcmExt, len(parts))}
	for i, ref := range parts {
		p := ref.part
		out.parts[i] = build(ref, &p.Mesh, p.VertexColors, authormeshchair.MdefPart{D: ref.d, Skin: p.Skin})
		for li := range p.LODs {
			l := &p.LODs[li]
			out.lods[i] = append(out.lods[i], build(ref, &l.Mesh, l.VertexColors, authormeshchair.MdefPart{D: ref.d, Skin: l.Skin}))
		}
	}
	return out, nil
}

// mdcmAttrSnap is one pool vertex's attributes, saved for rollback.
type mdcmAttrSnap struct {
	normal  math3d.Vec3
	uv, uv2 math3d.Vec2
	color   core.Color
	linear  math3d.Vec4
	joints  [4]uint16
	weights math3d.Vec4
}

func (p *mdcmAttrPool) snap(i int) mdcmAttrSnap {
	var s mdcmAttrSnap
	if p.hasNormals {
		s.normal = p.normals[i]
	}
	if p.hasUVs {
		s.uv = p.uvs[i]
	}
	if p.hasUV2s {
		s.uv2 = p.uv2s[i]
	}
	if p.hasColors {
		s.color = p.colors[i]
	}
	if p.hasLinearColors {
		s.linear = p.linearColors[i]
	}
	if p.hasSkin {
		s.joints, s.weights = p.skinJoints[i], p.skinWeights[i]
	}
	return s
}

func (p *mdcmAttrPool) Restore(i int, s mdcmAttrSnap) {
	if p.hasNormals {
		p.normals[i] = s.normal
	}
	if p.hasUVs {
		p.uvs[i] = s.uv
	}
	if p.hasUV2s {
		p.uv2s[i] = s.uv2
	}
	if p.hasColors {
		p.colors[i] = s.color
	}
	if p.hasLinearColors {
		p.linearColors[i] = s.linear
	}
	if p.hasSkin {
		p.skinJoints[i], p.skinWeights[i] = s.joints, s.weights
	}
}

// sameTex reports whether pool vertices i and j carry the same UVs and colours, so a vertex whose corners differ in them sits on a seam.
func (p *mdcmAttrPool) sameTex(i, j int) bool {
	return (!p.hasUVs || p.uvs[i] == p.uvs[j]) &&
		(!p.hasUV2s || p.uv2s[i] == p.uv2s[j]) &&
		(!p.hasColors || p.colors[i] == p.colors[j]) &&
		(!p.hasLinearColors || p.linearColors[i] == p.linearColors[j])
}

func (p *mdcmAttrPool) copyTex(dst, src int) {
	if p.hasUVs {
		p.uvs[dst] = p.uvs[src]
	}
	if p.hasUV2s {
		p.uv2s[dst] = p.uv2s[src]
	}
	if p.hasColors {
		p.colors[dst] = p.colors[src]
	}
	if p.hasLinearColors {
		p.linearColors[dst] = p.linearColors[src]
	}
}

// mdcmAttrChannels lists the scalar attributes the attribute quadrics measure, each normalized to a unit range.
func mdcmAttrChannels(p *mdcmAttrPool) []func(i int) float64 {
	var ch []func(i int) float64
	if p.hasUVs {
		ch = append(ch, func(i int) float64 { return float64(p.uvs[i].X) }, func(i int) float64 { return float64(p.uvs[i].Y) })
	}
	if p.hasUV2s {
		ch = append(ch, func(i int) float64 { return float64(p.uv2s[i].X) }, func(i int) float64 { return float64(p.uv2s[i].Y) })
	}
	if p.hasNormals {
		ch = append(ch,
			func(i int) float64 { return float64(p.normals[i].X) },
			func(i int) float64 { return float64(p.normals[i].Y) },
			func(i int) float64 { return float64(p.normals[i].Z) })
	}
	if p.hasColors {
		for shift := 24; shift >= 0; shift -= 8 {
			ch = append(ch, func(i int) float64 { return float64((uint32(p.colors[i])>>uint(shift))&0xff) / 255 })
		}
	}
	if p.hasLinearColors {
		ch = append(ch,
			func(i int) float64 { return float64(p.linearColors[i].X) },
			func(i int) float64 { return float64(p.linearColors[i].Y) },
			func(i int) float64 { return float64(p.linearColors[i].Z) },
			func(i int) float64 { return float64(p.linearColors[i].W) })
	}
	return ch
}

// mdcmAQ is a symmetric 5x5 attribute quadric over (x, y, z, s, 1), upper-triangular.
type mdcmAQ [15]float64

var mdcmAQIndex = func() (idx [5][5]int) {
	k := 0
	for i := range 5 {
		for j := i; j < 5; j++ {
			idx[i][j], idx[j][i] = k, k
			k++
		}
	}
	return idx
}()

// mdcmAttrPlane returns the quadric of (g.p + d - s)^2, where s = g.p + d interpolates the corner values s0..s2 linearly over the triangle (Hoppe 1999).
func mdcmAttrPlane(p0, p1, p2 [3]float64, s0, s1, s2 float64) (mdcmAQ, bool) {
	e1 := [3]float64{p1[0] - p0[0], p1[1] - p0[1], p1[2] - p0[2]}
	e2 := [3]float64{p2[0] - p0[0], p2[1] - p0[1], p2[2] - p0[2]}
	g11 := e1[0]*e1[0] + e1[1]*e1[1] + e1[2]*e1[2]
	g12 := e1[0]*e2[0] + e1[1]*e2[1] + e1[2]*e2[2]
	g22 := e2[0]*e2[0] + e2[1]*e2[1] + e2[2]*e2[2]
	det := g11*g22 - g12*g12
	if det <= mdcmEps*max(g11*g22, mdcmEps) {
		return mdcmAQ{}, false
	}
	ds1, ds2 := s1-s0, s2-s0
	a := (g22*ds1 - g12*ds2) / det
	b := (g11*ds2 - g12*ds1) / det
	g := [3]float64{a*e1[0] + b*e2[0], a*e1[1] + b*e2[1], a*e1[2] + b*e2[2]}
	d := s0 - (g[0]*p0[0] + g[1]*p0[1] + g[2]*p0[2])
	v := [5]float64{g[0], g[1], g[2], -1, d}
	var q mdcmAQ
	for i := range 5 {
		for j := i; j < 5; j++ {
			q[mdcmAQIndex[i][j]] = v[i] * v[j]
		}
	}
	return q, true
}

func mdcmAQEval(a, b []float64, p [3]float64, s float64) float64 {
	x := [5]float64{p[0], p[1], p[2], s, 1}
	var e float64
	for i := range 5 {
		for j := range 5 {
			k := mdcmAQIndex[i][j]
			e += (a[k] + b[k]) * x[i] * x[j]
		}
	}
	return max(e, 0)
}

// mdcmExtState is the per-collapse state of the Collapse options for one mesh.
type mdcmExtState struct {
	ext        *mdcmExt
	axis       int
	mirror     []int // spatial vertex's mirror image (itself on the plane), -1 when unpaired
	parent     []int // survivor a collapsed vertex merged into
	fixed      []bool
	isBoundary []bool
	preserve   bool
	sw         []float64
	chans      []func(i int) float64
	aq         []float64 // len(chans) attribute quadrics per spatial vertex
	repAttr    []int     // pool vertex whose attributes stand for the spatial vertex
	attrScale  float64
}

func newMdcmExtState(ext *mdcmExt, m *render3d.Mesh, pool *mdcmAttrPool, spatialID []int, spatialPos [][3]float64, tris []mdcmTri, isBoundary []bool, preserve bool) *mdcmExtState {
	if ext == nil {
		return nil
	}
	n := len(spatialPos)
	xs := &mdcmExtState{ext: ext, axis: ext.axis, isBoundary: isBoundary, preserve: preserve, parent: make([]int, n)}
	for i := range xs.parent {
		xs.parent[i] = i
	}
	xs.repAttr = make([]int, n)
	for i := range xs.repAttr {
		xs.repAttr[i] = -1
	}
	seam := make([]bool, n)
	for _, t := range tris {
		for c := range 3 {
			s, a := t.v[c], t.a[c]
			if xs.repAttr[s] < 0 {
				xs.repAttr[s] = a
			} else if !pool.sameTex(a, xs.repAttr[s]) {
				seam[s] = true
			}
		}
	}

	if ext.weights != nil && len(ext.weights) == len(m.Positions) {
		xs.sw = make([]float64, n)
		for i, s := range spatialID {
			xs.sw[s] = max(xs.sw[s], ext.weights[i])
		}
	}

	if ext.lockSeams || ext.border != nil {
		xs.fixed = make([]bool, n)
		locked := make([]bool, n)
		if ext.lockSeams {
			copy(locked, seam)
		}
		if len(ext.border) == len(m.Positions) {
			for i, s := range spatialID {
				locked[s] = locked[s] || ext.border[i]
			}
		}
		for s := range n {
			if locked[s] {
				ext.locked++
			}
			xs.fixed[s] = locked[s] || (preserve && isBoundary[s])
		}
	}

	if ext.attrWeight > 0 {
		xs.chans = mdcmAttrChannels(pool)
		nch := len(xs.chans)
		if nch > 0 {
			var lo, hi [3]float64
			has := false
			for _, p := range spatialPos {
				mdcmIncludeBounds(p, &lo, &hi, &has)
			}
			dx, dy, dz := hi[0]-lo[0], hi[1]-lo[1], hi[2]-lo[2]
			// Weight 1: a 1% attribute error costs as much as a 1% of the diagonal displacement.
			xs.attrScale = ext.attrWeight * (dx*dx + dy*dy + dz*dz)
			xs.aq = make([]float64, n*nch*15)
			for _, t := range tris {
				p0, p1, p2 := spatialPos[t.v[0]], spatialPos[t.v[1]], spatialPos[t.v[2]]
				for ch, f := range xs.chans {
					q, ok := mdcmAttrPlane(p0, p1, p2, f(t.a[0]), f(t.a[1]), f(t.a[2]))
					if !ok {
						continue
					}
					for c := range 3 {
						dst := xs.aq[(t.v[c]*nch+ch)*15:][:15]
						for k := range 15 {
							dst[k] += q[k]
						}
					}
				}
			}
		}
	}

	if xs.axis >= 0 {
		xs.mirror = mdcmMirrorPairs(spatialPos, xs.axis)
	}
	return xs
}

// mdcmMirrorPairs pairs each spatial vertex with its mirror image across the plane through the origin normal to axis, snapping vertices on the plane onto it.
func mdcmMirrorPairs(spatialPos [][3]float64, axis int) []int {
	n := len(spatialPos)
	cells := make(map[mdcmPosKey][]int, n)
	for s, p := range spatialPos {
		k := mdcmQuantizePos(p[0], p[1], p[2])
		cells[k] = append(cells[k], s)
	}
	mirror := make([]int, n)
	for s, p := range spatialPos {
		mirror[s] = -1
		if math.Abs(p[axis]) <= mdcmSymTol {
			mirror[s] = s
			continue
		}
		mp := p
		mp[axis] = -mp[axis]
		k := mdcmQuantizePos(mp[0], mp[1], mp[2])
		best, bestD := -1, mdcmSymTol
		for dx := int64(-2); dx <= 2; dx++ {
			for dy := int64(-2); dy <= 2; dy++ {
				for dz := int64(-2); dz <= 2; dz++ {
					for _, c := range cells[mdcmPosKey{k.X + dx, k.Y + dy, k.Z + dz}] {
						q := spatialPos[c]
						d := max(math.Abs(q[0]-mp[0]), math.Abs(q[1]-mp[1]), math.Abs(q[2]-mp[2]))
						if d < bestD || (d == bestD && best >= 0 && c < best) {
							best, bestD = c, d
						}
					}
				}
			}
		}
		mirror[s] = best
	}
	for s := range n {
		if m := mirror[s]; m >= 0 && mirror[m] != s {
			mirror[s] = -1
		}
	}
	for s := range n {
		if mirror[s] == s {
			spatialPos[s][axis] = 0
		}
	}
	return mirror
}

func (xs *mdcmExtState) isFixed(v int) bool {
	if xs.fixed != nil {
		return xs.fixed[v]
	}
	return xs.preserve && xs.isBoundary[v]
}

func (xs *mdcmExtState) Find(v int) int {
	for xs.parent[v] != v {
		v = xs.parent[v]
	}
	return v
}

// unpair drops the mirror links of a collapse that ran without its mirror image.
func (xs *mdcmExtState) unpair(v0, v1, m0, m1 int) {
	if m0 >= 0 && xs.mirror[m0] == v0 {
		xs.mirror[m0] = -1
	}
	if m1 >= 0 && xs.mirror[m1] == v1 {
		xs.mirror[m1] = -1
	}
	xs.mirror[v0] = -1
}

func (xs *mdcmExtState) Eval(a, b int, rev []int, spatialPos [][3]float64, quadrics []mdcmQuadric) (mdcmCollapse, bool) {
	bnd, pres := xs.isBoundary, xs.preserve
	if xs.fixed != nil {
		bnd, pres = xs.fixed, true
	}
	var extra func(pos [3]float64, t float64) float64
	if len(xs.aq) > 0 {
		v0, v1 := min(a, b), max(a, b)
		nch := len(xs.chans)
		r0, r1 := xs.repAttr[v0], xs.repAttr[v1]
		extra = func(pos [3]float64, t float64) float64 {
			var e float64
			for ch, f := range xs.chans {
				s := (1-t)*f(r0) + t*f(r1)
				e += mdcmAQEval(xs.aq[(v0*nch+ch)*15:][:15], xs.aq[(v1*nch+ch)*15:][:15], pos, s)
			}
			return xs.attrScale * e
		}
	}
	c, ok := mdcmEvalCollapse(a, b, rev, spatialPos, quadrics, bnd, pres, extra)
	if ok && xs.sw != nil {
		// Blender scales the cost of an edge by its endpoints' weights; here weighted vertices resist collapse.
		c.err *= 1 + xs.ext.vgFactor*(xs.sw[c.v0]+xs.sw[c.v1])
	}
	return c, ok
}

// merged updates the option state after v1 merged into v0 at pos, and, when seams are locked, gives every corner of a moved vertex the blended UVs and colours, so no corner keeps texture coordinates from where it used to be.
func (xs *mdcmExtState) merged(v0, v1 int, p0, p1, pos [3]float64, attrRemap map[int]int, incident []int, fromV1 int, tris []mdcmTri, pool *mdcmAttrPool, undo *mdcmUndo) {
	xs.parent[v1] = v0
	if xs.fixed != nil {
		xs.fixed[v0] = xs.fixed[v0] || xs.fixed[v1]
	}
	if xs.sw != nil {
		xs.sw[v0] = max(xs.sw[v0], xs.sw[v1])
	}
	if len(xs.aq) > 0 {
		nch := len(xs.chans)
		dst, src := xs.aq[v0*nch*15:][:nch*15], xs.aq[v1*nch*15:][:nch*15]
		for k := range dst {
			dst[k] += src[k]
		}
	}
	if len(attrRemap) == 0 {
		return
	}
	keys := make([]int, 0, len(attrRemap))
	for k := range attrRemap {
		keys = append(keys, k)
	}
	sort.Ints(keys)
	target := attrRemap[keys[0]]
	xs.repAttr[v0] = target
	if !xs.ext.lockSeams {
		return
	}
	synced := map[int]bool{target: true}
	sync := func(list []int) {
		for _, ti := range list {
			for c := range 3 {
				if tris[ti].v[c] != v0 {
					continue
				}
				a := tris[ti].a[c]
				if synced[a] {
					continue
				}
				synced[a] = true
				if undo != nil {
					undo.saveAttr(pool, a)
				}
				pool.copyTex(a, target)
			}
		}
	}
	if pos != p0 {
		sync(incident[:fromV1])
	}
	if pos != p1 {
		sync(incident[fromV1:])
	}
}

// mdcmUndo records what one collapse changes, so the first half of a mirrored pair rolls back when its mirror image cannot collapse.
type mdcmUndo struct {
	v0, v1   int
	tris     []int
	triState []mdcmTri
	attrs    []int
	attrSnap []mdcmAttrSnap
	seen     map[int]bool
	pos0     [3]float64
	q0       mdcmQuadric
	bnd0     bool
	rev0     int
	vt0, vt1 []int
	live     int
	fixed0   bool
	sw0      float64
	aq0      []float64
	rep0     int
}

func (u *mdcmUndo) capture(v0, v1 int, tris []mdcmTri, vertTris [][]int, spatialPos [][3]float64, quadrics []mdcmQuadric, isBoundary []bool, rev []int, liveTris int, xs *mdcmExtState) {
	u.v0, u.v1 = v0, v1
	seenTri := map[int]bool{}
	for _, list := range [2][]int{vertTris[v0], vertTris[v1]} {
		for _, ti := range list {
			if !seenTri[ti] {
				seenTri[ti] = true
				u.tris = append(u.tris, ti)
				u.triState = append(u.triState, tris[ti])
			}
		}
	}
	u.seen = map[int]bool{}
	u.pos0, u.q0, u.bnd0, u.rev0 = spatialPos[v0], quadrics[v0], isBoundary[v0], rev[v0]
	u.vt0, u.vt1, u.live = vertTris[v0], vertTris[v1], liveTris
	if xs.fixed != nil {
		u.fixed0 = xs.fixed[v0]
	}
	if xs.sw != nil {
		u.sw0 = xs.sw[v0]
	}
	if len(xs.aq) > 0 {
		nch := len(xs.chans)
		u.aq0 = append([]float64(nil), xs.aq[v0*nch*15:][:nch*15]...)
	}
	u.rep0 = xs.repAttr[v0]
}

func (u *mdcmUndo) saveAttr(pool *mdcmAttrPool, i int) {
	if u.seen[i] {
		return
	}
	u.seen[i] = true
	u.attrs = append(u.attrs, i)
	u.attrSnap = append(u.attrSnap, pool.snap(i))
}

func (u *mdcmUndo) Restore(tris []mdcmTri, vertTris [][]int, spatialPos [][3]float64, quadrics []mdcmQuadric, isBoundary []bool, rev []int, alive []bool, pool *mdcmAttrPool, xs *mdcmExtState) int {
	for k, ti := range u.tris {
		tris[ti] = u.triState[k]
	}
	for k := len(u.attrs) - 1; k >= 0; k-- {
		pool.Restore(u.attrs[k], u.attrSnap[k])
	}
	v0, v1 := u.v0, u.v1
	spatialPos[v0], quadrics[v0], isBoundary[v0], rev[v0] = u.pos0, u.q0, u.bnd0, u.rev0
	vertTris[v0], vertTris[v1] = u.vt0, u.vt1
	alive[v1] = true
	xs.parent[v1] = v1
	if xs.fixed != nil {
		xs.fixed[v0] = u.fixed0
	}
	if xs.sw != nil {
		xs.sw[v0] = u.sw0
	}
	if len(xs.aq) > 0 {
		nch := len(xs.chans)
		copy(xs.aq[v0*nch*15:][:nch*15], u.aq0)
	}
	xs.repAttr[v0] = u.rep0
	return u.live
}

// keepsFixed reports whether collapsing (v0, v1) leaves every locked vertex of its removed triangles at least one triangle, so a seam or border corner cannot vanish with its last face.
func (xs *mdcmExtState) keepsFixed(v0, v1 int, tris []mdcmTri, vertTris [][]int) bool {
	if xs.fixed == nil {
		return true
	}
	for _, ti := range vertTris[v0] {
		t := &tris[ti]
		if !t.alive || mdcmTriCorner(t.v, v1) < 0 {
			continue
		}
		for c := range 3 {
			u := t.v[c]
			if u == v0 || u == v1 || !xs.fixed[u] {
				continue
			}
			left := false
			for _, tu := range vertTris[u] {
				o := &tris[tu]
				if o.alive && (mdcmTriCorner(o.v, v0) < 0 || mdcmTriCorner(o.v, v1) < 0) {
					left = true
					break
				}
			}
			if !left {
				return false
			}
		}
	}
	return true
}
