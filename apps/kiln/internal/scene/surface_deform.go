package scene

import (
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
)

// DefaultSurfaceDeformFalloff is Blender's default Surface Deform interpolation falloff: the power that makes the nearest target faces dominate a vertex's binding.
const DefaultSurfaceDeformFalloff = 4.0

// SurfaceDeformOptions binds a mesh to a target surface and says which deformation of the target it follows. Exactly one of Deformed, Morphs and Clip is set.
type SurfaceDeformOptions struct {
	// Falloff is the power of the distance ratio that weights a vertex's target faces; at most 0 takes DefaultSurfaceDeformFalloff.
	Falloff float64
	// Strength scales the transferred displacement: 0 keeps the mesh, 1 follows the target fully, beyond 1 exaggerates.
	Strength float64
	// BindMaxDist leaves vertices farther than it from the rest target unbound and unmoved; 0 binds every vertex.
	BindMaxDist float64
	// Deformed is the target in its deformed state, with the rest target's visible parts and vertex counts; the bound mesh's geometry moves with it.
	Deformed *scenemodel.Built
	// Morphs writes, for every morph target of the target, a same-named morph target onto the bound mesh.
	Morphs bool
	// Clip names an embedded glTF clip of the target, sampled at FPS into one morph target per frame on the bound mesh and a clip of the same name that plays them.
	Clip string
	FPS  int
}

// SurfaceDeformMorph is one morph target written onto the bound mesh.
type SurfaceDeformMorph struct {
	Name            string  `json:"name"`
	Vertices        int     `json:"vertices"`
	MaxDisplacement float64 `json:"maxDisplacement"`
}

// SurfaceDeformReport summarises a surface deform.
type SurfaceDeformReport struct {
	Vertices        int                  `json:"vertices"`
	BoundVertices   int                  `json:"boundVertices"`
	UnboundVertices int                  `json:"unboundVertices"`
	TargetTriangles int                  `json:"targetTriangles"`
	MaxDisplacement float64              `json:"maxDisplacement"`
	Morphs          []SurfaceDeformMorph `json:"morphs,omitempty"`
	Frames          int                  `json:"frames,omitempty"`
	Warnings        []string             `json:"warnings,omitempty"`
	// Animation is the clip that plays the frame morph targets of a Clip deform, for the caller's export.
	Animation *scenemodel.GLBAnimation `json:"-"`
}

// sdefTarget is the target's visible parts flattened into one vertex array at rest, with its triangles and a BVH over them.
type sdefTarget struct {
	parts []drawablePart
	off   []int
	n     int
	tris  [][3]int32
	rest  [][3]float64
	bvh   *surfaceBVH
	h     float64
}

// sdefBind is one target triangle's share of a bound vertex: the barycentric point on it, the vertex's offset from that point in the triangle's frame divided by the frame's scale, and its normalised weight.
type sdefBind struct {
	tri  int32
	u, v float64
	off  [3]float64
	w    float64
}

// sdefVertex is one vertex of the bound mesh: where it lies at rest in world space, its world normal and tangent, the inverse of the matrix that placed it, and its binds (none when unbound).
type sdefVertex struct {
	d      *scenemodel.Drawable
	pi, vi int
	p      [3]float64
	n      [3]float64
	tan    [3]float64
	hasN   bool
	hasT   bool
	inv    [3][3]float64
	toW    [3][3]float64
	binds  []sdefBind
}

// SurfaceDeform is Blender's Surface Deform modifier: it binds every visible vertex of bound to the faces of target near it at rest, then moves it, or writes morph targets onto it, as the target deforms. A vertex is bound to the target triangles within its nearest distance plus the target's mean edge length, each placing it at its barycentric closest point plus an offset in the triangle's frame scaled with the triangle, weighted by ((d0+δ)/(d+δ))^falloff; so a target moved, rotated or uniformly scaled carries the mesh with exactly the same transform. Normals and tangents turn with the weighted rotation of the frames. UVs, colours and skin data are kept.
func SurfaceDeform(bound, target *scenemodel.Built, opts SurfaceDeformOptions) (SurfaceDeformReport, error) {
	var rep SurfaceDeformReport
	if bound == nil || target == nil {
		return rep, errors.New("surfacedeform needs a mesh and a target")
	}
	modes := 0
	if opts.Deformed != nil {
		modes++
	}
	if opts.Morphs {
		modes++
	}
	if opts.Clip != "" {
		modes++
	}
	if modes != 1 {
		return rep, errors.New("surfacedeform needs exactly one of a deformed target, the target's morph targets or a target clip")
	}
	if opts.Falloff <= 0 {
		opts.Falloff = DefaultSurfaceDeformFalloff
	}
	if math.IsNaN(opts.Strength) || math.IsInf(opts.Strength, 0) {
		return rep, fmt.Errorf("strength must be finite, got %v", opts.Strength)
	}

	tgt, err := newSDefTarget(target)
	if err != nil {
		return rep, err
	}
	rep.TargetTriangles = len(tgt.tris)
	verts, err := sdefBindMesh(bound, tgt, opts)
	if err != nil {
		return rep, err
	}
	rep.Vertices = len(verts)
	for i := range verts {
		if verts[i].binds != nil {
			rep.BoundVertices++
		} else {
			rep.UnboundVertices++
		}
	}

	switch {
	case opts.Deformed != nil:
		def, err := sdefTargetPositions(tgt, opts.Deformed)
		if err != nil {
			return rep, err
		}
		disp, nrm, tan := sdefEvaluate(verts, tgt, def, opts.Strength)
		rep.MaxDisplacement = sdefApplyGeometry(verts, disp, nrm, tan)
		if err := sdefRebaseMorphs(bound); err != nil {
			return rep, err
		}
	case opts.Morphs:
		names, deformed := sdefTargetMorphs(tgt)
		if len(names) == 0 {
			return rep, errors.New("the target has no morph targets")
		}
		var targets [][]sdefMorphOut
		for _, def := range deformed {
			targets = append(targets, sdefMorphTargets(verts, tgt, def, opts.Strength, nil))
		}
		if rep.Morphs, rep.MaxDisplacement, err = sdefWriteMorphs(bound, verts, names, targets); err != nil {
			return rep, err
		}
	default:
		if err := sdefClip(bound, target, tgt, verts, opts, &rep); err != nil {
			return rep, err
		}
	}
	rep.MaxDisplacement = sdefRound(rep.MaxDisplacement)
	return rep, nil
}

func newSDefTarget(b *scenemodel.Built) (*sdefTarget, error) {
	t := &sdefTarget{parts: visibleDrawableParts(b)}
	t.off = make([]int, len(t.parts))
	for i, dp := range t.parts {
		t.off[i] = t.n
		t.n += len(dp.d.Parts[dp.pi].Mesh.Positions)
	}
	t.rest = sdefWorldPositions(t.parts, t.n, false)
	var edges float64
	var tris [][3][3]float64
	for i, dp := range t.parts {
		off := t.off[i]
		forEachTriangle(dp.d.Parts[dp.pi].Mesh, func(i0, i1, i2 int) {
			// Start each triangle at its longest edge, the steadiest tangent for its frame.
			l01 := dot3(sub3(t.rest[off+i1], t.rest[off+i0]), sub3(t.rest[off+i1], t.rest[off+i0]))
			l12 := dot3(sub3(t.rest[off+i2], t.rest[off+i1]), sub3(t.rest[off+i2], t.rest[off+i1]))
			l20 := dot3(sub3(t.rest[off+i0], t.rest[off+i2]), sub3(t.rest[off+i0], t.rest[off+i2]))
			switch {
			case l12 > l01 && l12 >= l20:
				i0, i1, i2 = i1, i2, i0
			case l20 > l01 && l20 > l12:
				i0, i1, i2 = i2, i0, i1
			}
			a, b, c := t.rest[off+i0], t.rest[off+i1], t.rest[off+i2]
			if _, _, _, _, ok := sdefFrame(a, b, c); !ok {
				return
			}
			t.tris = append(t.tris, [3]int32{int32(off + i0), int32(off + i1), int32(off + i2)})
			tris = append(tris, [3][3]float64{a, b, c})
			edges += norm3(sub3(b, a)) + norm3(sub3(c, b)) + norm3(sub3(a, c))
		})
	}
	if len(t.tris) == 0 {
		return nil, errors.New("the target has no visible triangles")
	}
	t.h = edges / float64(3*len(t.tris))
	t.bvh = newSurfaceBVH(tris)
	return t, nil
}

// sdefWorldPositions places the vertices of parts in world space, at rest or at the current pose.
func sdefWorldPositions(parts []drawablePart, n int, posed bool) [][3]float64 {
	out := make([][3]float64, 0, n)
	jms := map[*scenemodel.Skin][]math3d.Mat4{}
	for _, dp := range parts {
		p := &dp.d.Parts[dp.pi]
		var mf func(int) math3d.Mat4
		if posed {
			mf = posedVertexMatrices(dp.d, dp.pi, jms)
		} else {
			mf = restVertexMatrices(dp.d, p, jms)
		}
		for v, pos := range p.Mesh.Positions {
			out = append(out, sdefVec(mf(v).TransformPoint(pos)))
		}
	}
	return out
}

// sdefTargetPositions returns the rest world positions of deformed, which must have tgt's visible parts and vertex counts.
func sdefTargetPositions(tgt *sdefTarget, deformed *scenemodel.Built) ([][3]float64, error) {
	parts := visibleDrawableParts(deformed)
	if len(parts) != len(tgt.parts) {
		return nil, fmt.Errorf("the deformed target has %d visible mesh parts, the target %d; they must match in the same order", len(parts), len(tgt.parts))
	}
	n := 0
	for i, dp := range parts {
		r := tgt.parts[i]
		nd, nr := len(dp.d.Parts[dp.pi].Mesh.Positions), len(r.d.Parts[r.pi].Mesh.Positions)
		if nd != nr {
			return nil, fmt.Errorf("part %d of %s has %d vertices in the deformed target but part %d of %s has %d in the target; vertex counts must match", dp.pi, drawableLabel(dp.d), nd, r.pi, drawableLabel(r.d), nr)
		}
		n += nd
	}
	return sdefWorldPositions(parts, n, false), nil
}

// sdefTargetMorphs returns the target's morph target names in first-seen order and, for each, the target's world positions with that target applied at weight 1.
func sdefTargetMorphs(tgt *sdefTarget) ([]string, [][][3]float64) {
	var names []string
	index := map[string]int{}
	var out [][][3]float64
	jms := map[*scenemodel.Skin][]math3d.Mat4{}
	for i, dp := range tgt.parts {
		dn := dp.d.MorphTargetNames()
		targets := dp.d.MorphTargets(dp.pi)
		p := &dp.d.Parts[dp.pi]
		mf := restVertexMatrices(dp.d, p, jms)
		for ti, name := range dn {
			k, ok := index[name]
			if !ok {
				k = len(names)
				index[name] = k
				names = append(names, name)
				out = append(out, slices.Clone(tgt.rest))
			}
			if ti >= len(targets) || len(targets[ti].Positions) != len(p.Mesh.Positions) {
				continue
			}
			for v, dl := range targets[ti].Positions {
				m := sdefMat3(mf(v))
				w := sdefMulVec(m, sdefVec(dl))
				q := &out[k][tgt.off[i]+v]
				*q = add3(*q, w)
			}
		}
	}
	return names, out
}

// sdefBindMesh binds every vertex of the visible parts of bound to tgt.
func sdefBindMesh(bound *scenemodel.Built, tgt *sdefTarget, opts SurfaceDeformOptions) ([]sdefVertex, error) {
	var verts []sdefVertex
	jms := map[*scenemodel.Skin][]math3d.Mat4{}
	for _, dp := range visibleDrawableParts(bound) {
		p := &dp.d.Parts[dp.pi]
		mf := restVertexMatrices(dp.d, p, jms)
		n := len(p.Mesh.Positions)
		for v := range n {
			m := mf(v)
			m3 := sdefMat3(m)
			inv, ok := sdefInverse(m3)
			if !ok {
				return nil, fmt.Errorf("part %d of %s: vertex %d has a singular rest matrix", dp.pi, drawableLabel(dp.d), v)
			}
			sv := sdefVertex{d: dp.d, pi: dp.pi, vi: v, p: sdefVec(m.TransformPoint(p.Mesh.Positions[v])), inv: inv, toW: m3}
			if len(p.Mesh.Normals) == n {
				// Normals go to world space through the inverse transpose.
				if nw, ok := sdefNormalize(sdefMulVecT(inv, sdefVec(p.Mesh.Normals[v]))); ok {
					sv.n, sv.hasN = nw, true
				}
			}
			if len(p.Mesh.Tangents) == n {
				t := p.Mesh.Tangents[v]
				if tw, ok := sdefNormalize(sdefMulVec(m3, [3]float64{float64(t.X), float64(t.Y), float64(t.Z)})); ok {
					sv.tan, sv.hasT = tw, true
				}
			}
			sv.binds = tgt.bind(sv.p, opts)
			verts = append(verts, sv)
		}
	}
	if len(verts) == 0 {
		return nil, errors.New("the mesh has no visible vertices")
	}
	return verts, nil
}

// bind returns p's binds to the target, nil when it lies beyond maxDist.
func (t *sdefTarget) bind(p [3]float64, opts SurfaceDeformOptions) []sdefBind {
	ti, d0 := t.bvh.closest(p, nil)
	if ti < 0 || (opts.BindMaxDist > 0 && d0 > opts.BindMaxDist) {
		return nil
	}
	r := d0 + t.h
	delta := 0.1 * t.h
	var binds []sdefBind
	var sum float64
	t.bvh.within(p, r, func(ti int32) {
		tr := &t.bvh.tris[ti]
		q, u, v := closestPointOnTri(p, tr[0], tr[1], tr[2])
		d := norm3(sub3(p, q))
		if d > r {
			return
		}
		w := math.Pow((d0+delta)/(d+delta), opts.Falloff)
		if w < 1e-6 {
			return
		}
		ft, fs, fn, scale, ok := sdefFrame(tr[0], tr[1], tr[2])
		if !ok {
			return
		}
		e := sub3(p, q)
		binds = append(binds, sdefBind{tri: ti, u: u, v: v, w: w, off: [3]float64{dot3(e, ft) / scale, dot3(e, fs) / scale, dot3(e, fn) / scale}})
		sum += w
	})
	if len(binds) == 0 {
		return nil
	}
	slices.SortFunc(binds, func(a, b sdefBind) int { return int(a.tri - b.tri) })
	for i := range binds {
		binds[i].w /= sum
	}
	return binds
}

// within calls f with every triangle whose bounds lie within r of p.
func (b *surfaceBVH) within(p [3]float64, r float64, f func(ti int32)) {
	if len(b.nodes) == 0 {
		return
	}
	r2 := r * r
	var stack [64]int32
	sp := 1
	for sp > 0 {
		sp--
		n := &b.nodes[stack[sp]]
		if pointAABBDistSq(p, n.lo, n.hi) > r2 {
			continue
		}
		if n.left < 0 {
			for _, ti := range b.order[n.start : n.start+n.count] {
				f(ti)
			}
			continue
		}
		stack[sp], stack[sp+1] = n.left, n.right
		sp += 2
	}
}

// sdefFrame returns triangle (a, b, c)'s orthonormal frame, along its first edge, across it and along its normal, and its scale, the root mean square of its edge lengths; not ok when it is a sliver.
func sdefFrame(a, b, c [3]float64) (t, s, n [3]float64, scale float64, ok bool) {
	e1, e2, e3 := sub3(b, a), sub3(c, b), sub3(a, c)
	cr := cross3(e1, sub3(c, a))
	cl, l1 := norm3(cr), norm3(e1)
	sq := dot3(e1, e1) + dot3(e2, e2) + dot3(e3, e3)
	if l1 <= 1e-12 || cl <= sdefSliver*sq {
		return t, s, n, 0, false
	}
	n = scale3(cr, 1/cl)
	t = scale3(e1, 1/l1)
	s = cross3(n, t)
	return t, s, n, math.Sqrt(sq / 3), true
}

// sdefSliver is the smallest ratio of twice a target triangle's area to its squared edge lengths that still gives it a frame: below it, as at a UV sphere's poles, its normal is noise.
const sdefSliver = 1e-6

// sdefEvaluate returns every vertex's world displacement and turned world normal and tangent with the target at def.
func sdefEvaluate(verts []sdefVertex, tgt *sdefTarget, def [][3]float64, strength float64) (disp, nrm, tan [][3]float64) {
	disp = make([][3]float64, len(verts))
	nrm = make([][3]float64, len(verts))
	tan = make([][3]float64, len(verts))
	for i := range verts {
		sv := &verts[i]
		nrm[i], tan[i] = sv.n, sv.tan
		if sv.binds == nil {
			continue
		}
		var pos [3]float64
		var rot [3][3]float64
		for _, b := range sv.binds {
			tri := tgt.tris[b.tri]
			rt := &tgt.bvh.tris[b.tri]
			rtT, rtS, rtN, rScale, _ := sdefFrame(rt[0], rt[1], rt[2])
			a, bb, c := def[tri[0]], def[tri[1]], def[tri[2]]
			q := add3(add3(scale3(a, 1-b.u-b.v), scale3(bb, b.u)), scale3(c, b.v))
			dT, dS, dN, dScale, ok := sdefFrame(a, bb, c)
			if !ok {
				// A collapsed triangle keeps the rest offset and turns nothing.
				dT, dS, dN, dScale = rtT, rtS, rtN, rScale
			}
			pi := add3(q, scale3(add3(add3(scale3(dT, b.off[0]), scale3(dS, b.off[1])), scale3(dN, b.off[2])), dScale))
			pos = add3(pos, scale3(pi, b.w))
			for r := range 3 {
				for c := range 3 {
					rot[r][c] += b.w * (dT[r]*rtT[c] + dS[r]*rtS[c] + dN[r]*rtN[c])
				}
			}
		}
		disp[i] = scale3(sub3(pos, sv.p), strength)
		if sv.hasN {
			nrm[i] = sdefTurn(rot, sv.n, strength)
		}
		if sv.hasT {
			tan[i] = sdefTurn(rot, sv.tan, strength)
		}
	}
	return disp, nrm, tan
}

// sdefTurn returns unit v turned by rot, blended by strength.
func sdefTurn(rot [3][3]float64, v [3]float64, strength float64) [3]float64 {
	w := sdefMulVec(rot, v)
	w = add3(v, scale3(sub3(w, v), strength))
	if u, ok := sdefNormalize(w); ok {
		return u
	}
	return v
}

// sdefApplyGeometry moves the bound vertices by disp and gives them nrm and tan, returning the largest displacement.
func sdefApplyGeometry(verts []sdefVertex, disp, nrm, tan [][3]float64) float64 {
	cloned := map[*scenemodel.Part]bool{}
	var maxD float64
	for i := range verts {
		sv := &verts[i]
		if sv.binds == nil {
			continue
		}
		p := &sv.d.Parts[sv.pi]
		if !cloned[p] {
			cloned[p] = true
			p.Mesh.Positions = slices.Clone(p.Mesh.Positions)
			p.Mesh.Normals = slices.Clone(p.Mesh.Normals)
			p.Mesh.Tangents = slices.Clone(p.Mesh.Tangents)
		}
		maxD = max(maxD, norm3(disp[i]))
		dl := sdefMulVec(sv.inv, disp[i])
		pos := &p.Mesh.Positions[sv.vi]
		*pos = math3d.Vec3{X: float32(float64(pos.X) + dl[0]), Y: float32(float64(pos.Y) + dl[1]), Z: float32(float64(pos.Z) + dl[2])}
		if sv.hasN {
			p.Mesh.Normals[sv.vi] = sdefLocalNormal(sv, nrm[i])
		}
		if sv.hasT {
			t := &p.Mesh.Tangents[sv.vi]
			l := sdefLocalTangent(sv, tan[i])
			t.X, t.Y, t.Z = l.X, l.Y, l.Z
		}
	}
	return maxD
}

func sdefLocalNormal(sv *sdefVertex, nw [3]float64) math3d.Vec3 {
	n, ok := sdefNormalize(sdefMulVecT(sv.toW, nw))
	if !ok {
		return sdefF32(nw)
	}
	return sdefF32(n)
}

func sdefLocalTangent(sv *sdefVertex, tw [3]float64) math3d.Vec3 {
	t, ok := sdefNormalize(sdefMulVec(sv.inv, tw))
	if !ok {
		return sdefF32(tw)
	}
	return sdefF32(t)
}

// sdefRebaseMorphs sets the morph targets of every drawable in b again, so their base shape is the part's moved mesh.
func sdefRebaseMorphs(b *scenemodel.Built) error {
	for _, d := range b.Drawables {
		if d == nil || len(d.MorphTargetNames()) == 0 {
			continue
		}
		weights := d.MorphWeights()
		all := make([][]scenemodel.MorphTarget, len(d.Parts))
		for pi := range d.Parts {
			all[pi] = d.MorphTargets(pi)
		}
		for pi := range d.Parts {
			if err := d.SetMorphTargets(pi, all[pi]); err != nil {
				return err
			}
		}
		if err := d.SetMorphWeights(weights); err != nil {
			return err
		}
	}
	return nil
}

// sdefMorphOut is one bound vertex's morph delta in its part's bind space and its world length, and the whole world displacement the target's deformation gives it.
type sdefMorphOut struct {
	pos, nrm math3d.Vec3
	world    float64
	disp     [3]float64
}

// sdefMorphTargets returns each bound vertex's morph delta following def, less, when less is not nil, the world displacement less gives every vertex by other means, such as bone offsets.
func sdefMorphTargets(verts []sdefVertex, tgt *sdefTarget, def [][3]float64, strength float64, less [][3]float64) []sdefMorphOut {
	disp, nrm, _ := sdefEvaluate(verts, tgt, def, strength)
	out := make([]sdefMorphOut, len(verts))
	for i := range verts {
		sv := &verts[i]
		if sv.binds == nil {
			continue
		}
		out[i].disp = disp[i]
		d := disp[i]
		if less != nil {
			d = sub3(d, less[i])
		}
		out[i].pos = sdefF32(sdefMulVec(sv.inv, d))
		out[i].world = norm3(d)
		if sv.hasN {
			p := &sv.d.Parts[sv.pi]
			out[i].nrm = sdefLocalNormal(sv, nrm[i]).Sub(p.Mesh.Normals[sv.vi])
		}
	}
	return out
}

// sdefWriteMorphs appends one morph target per name to every bound drawable, after the targets it already has, and returns each target's statistics.
func sdefWriteMorphs(bound *scenemodel.Built, verts []sdefVertex, names []string, targets [][]sdefMorphOut) ([]SurfaceDeformMorph, float64, error) {
	stats := make([]SurfaceDeformMorph, len(names))
	var maxD float64
	for k, name := range names {
		stats[k].Name = name
		for i := range verts {
			if w := targets[k][i].world; w > 1e-9 {
				stats[k].Vertices++
				stats[k].MaxDisplacement = max(stats[k].MaxDisplacement, w)
			}
		}
		maxD = max(maxD, stats[k].MaxDisplacement)
		stats[k].MaxDisplacement = sdefRound(stats[k].MaxDisplacement)
	}

	// Group the vertices by drawable and part.
	type partKey struct {
		d  *scenemodel.Drawable
		pi int
	}
	first := map[partKey]int{}
	var order []*scenemodel.Drawable
	seen := map[*scenemodel.Drawable]bool{}
	for i := range verts {
		k := partKey{verts[i].d, verts[i].pi}
		if _, ok := first[k]; !ok {
			first[k] = i
		}
		if !seen[verts[i].d] {
			seen[verts[i].d] = true
			order = append(order, verts[i].d)
		}
	}
	for _, d := range order {
		existing := d.MorphTargetNames()
		for _, name := range names {
			if slices.Contains(existing, name) {
				return nil, 0, fmt.Errorf("%s already has a morph target named %q", drawableLabel(d), name)
			}
		}
		weights := append(d.MorphWeights(), make([]float32, len(names))...)
		all := make([][]scenemodel.MorphTarget, len(d.Parts))
		for pi := range d.Parts {
			n := len(d.Parts[pi].Mesh.Positions)
			ts := d.MorphTargets(pi)
			if len(ts) != len(existing) {
				ts = make([]scenemodel.MorphTarget, len(existing))
				for ti := range ts {
					ts[ti] = scenemodel.MorphTarget{Name: existing[ti], Positions: make([]math3d.Vec3, n)}
				}
			}
			start, ok := first[partKey{d, pi}]
			hasN := ok && verts[start].hasN
			for k, name := range names {
				mt := scenemodel.MorphTarget{Name: name, Positions: make([]math3d.Vec3, n)}
				if hasN {
					mt.Normals = make([]math3d.Vec3, n)
				}
				if ok {
					for v := range n {
						o := targets[k][start+v]
						mt.Positions[v] = o.pos
						if hasN {
							mt.Normals[v] = o.nrm
						}
					}
				}
				ts = append(ts, mt)
			}
			all[pi] = ts
		}
		for pi := range d.Parts {
			if err := d.SetMorphTargets(pi, all[pi]); err != nil {
				return nil, 0, err
			}
		}
		if err := d.SetMorphWeights(weights); err != nil {
			return nil, 0, err
		}
	}
	return stats, maxD, nil
}

// sdefClip samples target's embedded clip opts.Clip at opts.FPS into one morph target per frame on bound, and a clip of the same name that plays them in turn.
func sdefClip(bound, target *scenemodel.Built, tgt *sdefTarget, verts []sdefVertex, opts SurfaceDeformOptions, rep *SurfaceDeformReport) error {
	if opts.FPS <= 0 {
		return fmt.Errorf("fps must be positive, got %d", opts.FPS)
	}
	dur, ok := GLTFClipDuration(target, opts.Clip)
	if !ok {
		return fmt.Errorf("the target has no embedded clip %q", opts.Clip)
	}
	for _, mc := range func() []ModelClip { c, _ := ModelClips(bound, 30); return c }() {
		if mc.Animation.Name == opts.Clip {
			return fmt.Errorf("the mesh already has a clip named %q", opts.Clip)
		}
	}
	for _, sv := range verts {
		if partSkinned(sv.d, &sv.d.Parts[sv.pi]) {
			rep.Warnings = append(rep.Warnings, "the mesh is skinned: its frame morph targets add to its own skinning, so bind an unskinned mesh or play the clip without its skeleton")
			break
		}
	}
	frames := int(math.Floor(dur*float64(opts.FPS)+1e-9)) + 1
	restore := SnapshotNodeLocals(target)
	defer restore()
	names := make([]string, frames)
	times := make([]float32, frames)
	var outs [][]sdefMorphOut
	for f := range frames {
		ts := min(float64(f)/float64(opts.FPS), dur)
		if _, err := PoseGLTFClip(target, opts.Clip, ts); err != nil {
			return err
		}
		def := sdefWorldPositions(tgt.parts, tgt.n, true)
		outs = append(outs, sdefMorphTargets(verts, tgt, def, opts.Strength, nil))
		names[f] = fmt.Sprintf("%s_%03d", opts.Clip, f)
		times[f] = float32(ts)
	}
	if frames > 1 && times[frames-1] <= times[frames-2] {
		// The last frame landed on the clip's end within rounding of the one before.
		frames--
		names, times, outs = names[:frames], times[:frames], outs[:frames]
	}
	morphs, maxD, err := sdefWriteMorphs(bound, verts, names, outs)
	if err != nil {
		return err
	}
	rep.Morphs, rep.MaxDisplacement, rep.Frames = morphs, maxD, frames

	anim := &scenemodel.GLBAnimation{Name: opts.Clip, Times: times}
	seen := map[*scenemodel.Drawable]bool{}
	for _, sv := range verts {
		d := sv.d
		if seen[d] {
			continue
		}
		seen[d] = true
		base := d.MorphWeights()
		start := len(base) - frames
		ch := scenemodel.GLBChannel{Node: d.Node, NodeName: d.Node.Name, Path: scenemodel.GLBPathWeights, Weights: make([][]float32, frames)}
		for f := range frames {
			w := slices.Clone(base)
			w[start+f] = 1
			ch.Weights[f] = w
		}
		anim.Channels = append(anim.Channels, ch)
	}
	rep.Animation = anim
	return nil
}

func sdefVec(v math3d.Vec3) [3]float64 {
	return [3]float64{float64(v.X), float64(v.Y), float64(v.Z)}
}

func sdefF32(v [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])}
}

func sdefNormalize(v [3]float64) ([3]float64, bool) {
	l := norm3(v)
	if l <= 1e-20 || math.IsNaN(l) || math.IsInf(l, 0) {
		return v, false
	}
	return scale3(v, 1/l), true
}

// sdefMat3 returns the upper 3x3 of column-major m as rows.
func sdefMat3(m math3d.Mat4) [3][3]float64 {
	var r [3][3]float64
	for i := range 3 {
		for j := range 3 {
			r[i][j] = float64(m[j*4+i])
		}
	}
	return r
}

func sdefMulVec(m [3][3]float64, v [3]float64) [3]float64 {
	return [3]float64{dot3(m[0], v), dot3(m[1], v), dot3(m[2], v)}
}

// sdefMulVecT returns m transposed times v.
func sdefMulVecT(m [3][3]float64, v [3]float64) [3]float64 {
	return [3]float64{
		m[0][0]*v[0] + m[1][0]*v[1] + m[2][0]*v[2],
		m[0][1]*v[0] + m[1][1]*v[1] + m[2][1]*v[2],
		m[0][2]*v[0] + m[1][2]*v[1] + m[2][2]*v[2],
	}
}

func sdefInverse(m [3][3]float64) ([3][3]float64, bool) {
	c0 := cross3(m[1], m[2])
	det := dot3(m[0], c0)
	if math.Abs(det) < skinSingularDet || math.IsNaN(det) {
		return m, false
	}
	c1 := cross3(m[2], m[0])
	c2 := cross3(m[0], m[1])
	inv := 1 / det
	// The inverse's columns are the cofactor rows over the determinant.
	var r [3][3]float64
	for i := range 3 {
		r[i] = [3]float64{c0[i] * inv, c1[i] * inv, c2[i] * inv}
	}
	return r, true
}

func sdefRound(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
