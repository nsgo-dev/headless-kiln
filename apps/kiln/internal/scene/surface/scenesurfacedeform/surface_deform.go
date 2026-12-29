package scenesurfacedeform

import (
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore7"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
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
type SdefTarget struct {
	Parts []scenecore3.DrawablePart `json:"-" yaml:"-" xml:"-"`
	off   []int
	N     int `json:"-" yaml:"-" xml:"-"`
	Tris  [][3]int32
	Rest  [][3]float64 `json:"-" yaml:"-" xml:"-"`
	bvh   *scenecore7.SurfaceBVH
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
type SdefVertex struct {
	D      *scenemodel.Drawable `json:"-" yaml:"-" xml:"-"`
	Pi, Vi int
	P      [3]float64
	n      [3]float64
	tan    [3]float64
	HasN   bool `json:"-" yaml:"-" xml:"-"`
	hasT   bool
	inv    [3][3]float64
	toW    [3][3]float64
	Binds  []sdefBind `json:"-" yaml:"-" xml:"-"`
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

	tgt, err := NewSDefTarget(target)
	if err != nil {
		return rep, err
	}
	rep.TargetTriangles = len(tgt.Tris)
	verts, err := SdefBindMesh(bound, tgt, opts)
	if err != nil {
		return rep, err
	}
	rep.Vertices = len(verts)
	for i := range verts {
		if verts[i].Binds != nil {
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
		if err := SdefRebaseMorphs(bound); err != nil {
			return rep, err
		}
	case opts.Morphs:
		names, deformed := SdefTargetMorphs(tgt)
		if len(names) == 0 {
			return rep, errors.New("the target has no morph targets")
		}
		var targets [][]SdefMorphOut
		for _, def := range deformed {
			targets = append(targets, SdefMorphTargets(verts, tgt, def, opts.Strength, nil))
		}
		if rep.Morphs, rep.MaxDisplacement, err = SdefWriteMorphs(bound, verts, names, targets); err != nil {
			return rep, err
		}
	default:
		if err := sdefClip(bound, target, tgt, verts, opts, &rep); err != nil {
			return rep, err
		}
	}
	rep.MaxDisplacement = SdefRound(rep.MaxDisplacement)
	return rep, nil
}

func NewSDefTarget(b *scenemodel.Built) (*SdefTarget, error) {
	t := &SdefTarget{Parts: scenecore5.VisibleDrawableParts(b)}
	t.off = make([]int, len(t.Parts))
	for i, dp := range t.Parts {
		t.off[i] = t.N
		t.N += len(dp.D.Parts[dp.Pi].Mesh.Positions)
	}
	t.Rest = SdefWorldPositions(t.Parts, t.N, false)
	var edges float64
	var tris [][3][3]float64
	for i, dp := range t.Parts {
		off := t.off[i]
		scenecore2.ForEachTriangle(dp.D.Parts[dp.Pi].Mesh, func(i0, i1, i2 int) {
			// Start each triangle at its longest edge, the steadiest tangent for its frame.
			l01 := scenecore3.Dot3(scenecore3.Sub3(t.Rest[off+i1], t.Rest[off+i0]), scenecore3.Sub3(t.Rest[off+i1], t.Rest[off+i0]))
			l12 := scenecore3.Dot3(scenecore3.Sub3(t.Rest[off+i2], t.Rest[off+i1]), scenecore3.Sub3(t.Rest[off+i2], t.Rest[off+i1]))
			l20 := scenecore3.Dot3(scenecore3.Sub3(t.Rest[off+i0], t.Rest[off+i2]), scenecore3.Sub3(t.Rest[off+i0], t.Rest[off+i2]))
			switch {
			case l12 > l01 && l12 >= l20:
				i0, i1, i2 = i1, i2, i0
			case l20 > l01 && l20 > l12:
				i0, i1, i2 = i2, i0, i1
			}
			a, b, c := t.Rest[off+i0], t.Rest[off+i1], t.Rest[off+i2]
			if _, _, _, _, ok := sdefFrame(a, b, c); !ok {
				return
			}
			t.Tris = append(t.Tris, [3]int32{int32(off + i0), int32(off + i1), int32(off + i2)})
			tris = append(tris, [3][3]float64{a, b, c})
			edges += scenesculpt.Norm3(scenecore3.Sub3(b, a)) + scenesculpt.Norm3(scenecore3.Sub3(c, b)) + scenesculpt.Norm3(scenecore3.Sub3(a, c))
		})
	}
	if len(t.Tris) == 0 {
		return nil, errors.New("the target has no visible triangles")
	}
	t.h = edges / float64(3*len(t.Tris))
	t.bvh = scenecore8.NewSurfaceBVH(tris)
	return t, nil
}

// sdefWorldPositions places the vertices of parts in world space, at rest or at the current pose.
func SdefWorldPositions(parts []scenecore3.DrawablePart, n int, posed bool) [][3]float64 {
	out := make([][3]float64, 0, n)
	jms := map[*scenemodel.Skin][]math3d.Mat4{}
	for _, dp := range parts {
		p := &dp.D.Parts[dp.Pi]
		var mf func(int) math3d.Mat4
		if posed {
			mf = scenecore6.PosedVertexMatrices(dp.D, dp.Pi, jms)
		} else {
			mf = scenecore5.RestVertexMatrices(dp.D, p, jms)
		}
		for v, pos := range p.Mesh.Positions {
			out = append(out, SdefVec(mf(v).TransformPoint(pos)))
		}
	}
	return out
}

// sdefTargetPositions returns the rest world positions of deformed, which must have tgt's visible parts and vertex counts.
func sdefTargetPositions(tgt *SdefTarget, deformed *scenemodel.Built) ([][3]float64, error) {
	parts := scenecore5.VisibleDrawableParts(deformed)
	if len(parts) != len(tgt.Parts) {
		return nil, fmt.Errorf("the deformed target has %d visible mesh parts, the target %d; they must match in the same order", len(parts), len(tgt.Parts))
	}
	n := 0
	for i, dp := range parts {
		r := tgt.Parts[i]
		nd, nr := len(dp.D.Parts[dp.Pi].Mesh.Positions), len(r.D.Parts[r.Pi].Mesh.Positions)
		if nd != nr {
			return nil, fmt.Errorf("part %d of %s has %d vertices in the deformed target but part %d of %s has %d in the target; vertex counts must match", dp.Pi, scenecore3.DrawableLabel(dp.D), nd, r.Pi, scenecore3.DrawableLabel(r.D), nr)
		}
		n += nd
	}
	return SdefWorldPositions(parts, n, false), nil
}

// sdefTargetMorphs returns the target's morph target names in first-seen order and, for each, the target's world positions with that target applied at weight 1.
func SdefTargetMorphs(tgt *SdefTarget) ([]string, [][][3]float64) {
	var names []string
	index := map[string]int{}
	var out [][][3]float64
	jms := map[*scenemodel.Skin][]math3d.Mat4{}
	for i, dp := range tgt.Parts {
		dn := dp.D.MorphTargetNames()
		targets := dp.D.MorphTargets(dp.Pi)
		p := &dp.D.Parts[dp.Pi]
		mf := scenecore5.RestVertexMatrices(dp.D, p, jms)
		for ti, name := range dn {
			k, ok := index[name]
			if !ok {
				k = len(names)
				index[name] = k
				names = append(names, name)
				out = append(out, slices.Clone(tgt.Rest))
			}
			if ti >= len(targets) || len(targets[ti].Positions) != len(p.Mesh.Positions) {
				continue
			}
			for v, dl := range targets[ti].Positions {
				m := SdefMat3(mf(v))
				w := SdefMulVec(m, SdefVec(dl))
				q := &out[k][tgt.off[i]+v]
				*q = scenecore1.Add3(*q, w)
			}
		}
	}
	return names, out
}

// sdefBindMesh binds every vertex of the visible parts of bound to tgt.
func SdefBindMesh(bound *scenemodel.Built, tgt *SdefTarget, opts SurfaceDeformOptions) ([]SdefVertex, error) {
	var verts []SdefVertex
	jms := map[*scenemodel.Skin][]math3d.Mat4{}
	for _, dp := range scenecore5.VisibleDrawableParts(bound) {
		p := &dp.D.Parts[dp.Pi]
		mf := scenecore5.RestVertexMatrices(dp.D, p, jms)
		n := len(p.Mesh.Positions)
		for v := range n {
			m := mf(v)
			m3 := SdefMat3(m)
			inv, ok := SdefInverse(m3)
			if !ok {
				return nil, fmt.Errorf("part %d of %s: vertex %d has a singular rest matrix", dp.Pi, scenecore3.DrawableLabel(dp.D), v)
			}
			sv := SdefVertex{D: dp.D, Pi: dp.Pi, Vi: v, P: SdefVec(m.TransformPoint(p.Mesh.Positions[v])), inv: inv, toW: m3}
			if len(p.Mesh.Normals) == n {
				// Normals go to world space through the inverse transpose.
				if nw, ok := SdefNormalize(SdefMulVecT(inv, SdefVec(p.Mesh.Normals[v]))); ok {
					sv.n, sv.HasN = nw, true
				}
			}
			if len(p.Mesh.Tangents) == n {
				t := p.Mesh.Tangents[v]
				if tw, ok := SdefNormalize(SdefMulVec(m3, [3]float64{float64(t.X), float64(t.Y), float64(t.Z)})); ok {
					sv.tan, sv.hasT = tw, true
				}
			}
			sv.Binds = tgt.Bind(sv.P, opts)
			verts = append(verts, sv)
		}
	}
	if len(verts) == 0 {
		return nil, errors.New("the mesh has no visible vertices")
	}
	return verts, nil
}

// bind returns p's binds to the target, nil when it lies beyond maxDist.
func (t *SdefTarget) Bind(p [3]float64, opts SurfaceDeformOptions) []sdefBind {
	ti, d0 := t.bvh.Closest(p, nil)
	if ti < 0 || (opts.BindMaxDist > 0 && d0 > opts.BindMaxDist) {
		return nil
	}
	r := d0 + t.h
	delta := 0.1 * t.h
	var binds []sdefBind
	var sum float64
	t.bvh.Within(p, r, func(ti int32) {
		tr := &t.bvh.Tris[ti]
		q, u, v := scenecore4.ClosestPointOnTri(p, tr[0], tr[1], tr[2])
		d := scenesculpt.Norm3(scenecore3.Sub3(p, q))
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
		e := scenecore3.Sub3(p, q)
		binds = append(binds, sdefBind{tri: ti, u: u, v: v, w: w, off: [3]float64{scenecore3.Dot3(e, ft) / scale, scenecore3.Dot3(e, fs) / scale, scenecore3.Dot3(e, fn) / scale}})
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

// sdefFrame returns triangle (a, b, c)'s orthonormal frame, along its first edge, across it and along its normal, and its scale, the root mean square of its edge lengths; not ok when it is a sliver.
func sdefFrame(a, b, c [3]float64) (t, s, n [3]float64, scale float64, ok bool) {
	e1, e2, e3 := scenecore3.Sub3(b, a), scenecore3.Sub3(c, b), scenecore3.Sub3(a, c)
	cr := scenecore3.Cross3(e1, scenecore3.Sub3(c, a))
	cl, l1 := scenesculpt.Norm3(cr), scenesculpt.Norm3(e1)
	sq := scenecore3.Dot3(e1, e1) + scenecore3.Dot3(e2, e2) + scenecore3.Dot3(e3, e3)
	if l1 <= 1e-12 || cl <= SdefSliver*sq {
		return t, s, n, 0, false
	}
	n = scenesculpt.Scale3(cr, 1/cl)
	t = scenesculpt.Scale3(e1, 1/l1)
	s = scenecore3.Cross3(n, t)
	return t, s, n, math.Sqrt(sq / 3), true
}

// sdefSliver is the smallest ratio of twice a target triangle's area to its squared edge lengths that still gives it a frame: below it, as at a UV sphere's poles, its normal is noise.
const SdefSliver = 1e-6

// sdefEvaluate returns every vertex's world displacement and turned world normal and tangent with the target at def.
func sdefEvaluate(verts []SdefVertex, tgt *SdefTarget, def [][3]float64, strength float64) (disp, nrm, tan [][3]float64) {
	disp = make([][3]float64, len(verts))
	nrm = make([][3]float64, len(verts))
	tan = make([][3]float64, len(verts))
	for i := range verts {
		sv := &verts[i]
		nrm[i], tan[i] = sv.n, sv.tan
		if sv.Binds == nil {
			continue
		}
		var pos [3]float64
		var rot [3][3]float64
		for _, b := range sv.Binds {
			tri := tgt.Tris[b.tri]
			rt := &tgt.bvh.Tris[b.tri]
			rtT, rtS, rtN, rScale, _ := sdefFrame(rt[0], rt[1], rt[2])
			a, bb, c := def[tri[0]], def[tri[1]], def[tri[2]]
			q := scenecore1.Add3(scenecore1.Add3(scenesculpt.Scale3(a, 1-b.u-b.v), scenesculpt.Scale3(bb, b.u)), scenesculpt.Scale3(c, b.v))
			dT, dS, dN, dScale, ok := sdefFrame(a, bb, c)
			if !ok {
				// A collapsed triangle keeps the rest offset and turns nothing.
				dT, dS, dN, dScale = rtT, rtS, rtN, rScale
			}
			pi := scenecore1.Add3(q, scenesculpt.Scale3(scenecore1.Add3(scenecore1.Add3(scenesculpt.Scale3(dT, b.off[0]), scenesculpt.Scale3(dS, b.off[1])), scenesculpt.Scale3(dN, b.off[2])), dScale))
			pos = scenecore1.Add3(pos, scenesculpt.Scale3(pi, b.w))
			for r := range 3 {
				for c := range 3 {
					rot[r][c] += b.w * (dT[r]*rtT[c] + dS[r]*rtS[c] + dN[r]*rtN[c])
				}
			}
		}
		disp[i] = scenesculpt.Scale3(scenecore3.Sub3(pos, sv.P), strength)
		if sv.HasN {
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
	w := SdefMulVec(rot, v)
	w = scenecore1.Add3(v, scenesculpt.Scale3(scenecore3.Sub3(w, v), strength))
	if u, ok := SdefNormalize(w); ok {
		return u
	}
	return v
}

// sdefApplyGeometry moves the bound vertices by disp and gives them nrm and tan, returning the largest displacement.
func sdefApplyGeometry(verts []SdefVertex, disp, nrm, tan [][3]float64) float64 {
	cloned := map[*scenemodel.Part]bool{}
	var maxD float64
	for i := range verts {
		sv := &verts[i]
		if sv.Binds == nil {
			continue
		}
		p := &sv.D.Parts[sv.Pi]
		if !cloned[p] {
			cloned[p] = true
			p.Mesh.Positions = slices.Clone(p.Mesh.Positions)
			p.Mesh.Normals = slices.Clone(p.Mesh.Normals)
			p.Mesh.Tangents = slices.Clone(p.Mesh.Tangents)
		}
		maxD = max(maxD, scenesculpt.Norm3(disp[i]))
		dl := SdefMulVec(sv.inv, disp[i])
		pos := &p.Mesh.Positions[sv.Vi]
		*pos = math3d.Vec3{X: float32(float64(pos.X) + dl[0]), Y: float32(float64(pos.Y) + dl[1]), Z: float32(float64(pos.Z) + dl[2])}
		if sv.HasN {
			p.Mesh.Normals[sv.Vi] = sdefLocalNormal(sv, nrm[i])
		}
		if sv.hasT {
			t := &p.Mesh.Tangents[sv.Vi]
			l := sdefLocalTangent(sv, tan[i])
			t.X, t.Y, t.Z = l.X, l.Y, l.Z
		}
	}
	return maxD
}

func sdefLocalNormal(sv *SdefVertex, nw [3]float64) math3d.Vec3 {
	n, ok := SdefNormalize(SdefMulVecT(sv.toW, nw))
	if !ok {
		return SdefF32(nw)
	}
	return SdefF32(n)
}

func sdefLocalTangent(sv *SdefVertex, tw [3]float64) math3d.Vec3 {
	t, ok := SdefNormalize(SdefMulVec(sv.inv, tw))
	if !ok {
		return SdefF32(tw)
	}
	return SdefF32(t)
}

// sdefRebaseMorphs sets the morph targets of every drawable in b again, so their base shape is the part's moved mesh.
func SdefRebaseMorphs(b *scenemodel.Built) error {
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
type SdefMorphOut struct {
	Pos, Nrm math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	World    float64
	Disp     [3]float64
}

// sdefMorphTargets returns each bound vertex's morph delta following def, less, when less is not nil, the world displacement less gives every vertex by other means, such as bone offsets.
func SdefMorphTargets(verts []SdefVertex, tgt *SdefTarget, def [][3]float64, strength float64, less [][3]float64) []SdefMorphOut {
	disp, nrm, _ := sdefEvaluate(verts, tgt, def, strength)
	out := make([]SdefMorphOut, len(verts))
	for i := range verts {
		sv := &verts[i]
		if sv.Binds == nil {
			continue
		}
		out[i].Disp = disp[i]
		d := disp[i]
		if less != nil {
			d = scenecore3.Sub3(d, less[i])
		}
		out[i].Pos = SdefF32(SdefMulVec(sv.inv, d))
		out[i].World = scenesculpt.Norm3(d)
		if sv.HasN {
			p := &sv.D.Parts[sv.Pi]
			out[i].Nrm = sdefLocalNormal(sv, nrm[i]).Sub(p.Mesh.Normals[sv.Vi])
		}
	}
	return out
}

// sdefWriteMorphs appends one morph target per name to every bound drawable, after the targets it already has, and returns each target's statistics.
func SdefWriteMorphs(bound *scenemodel.Built, verts []SdefVertex, names []string, targets [][]SdefMorphOut) ([]SurfaceDeformMorph, float64, error) {
	stats := make([]SurfaceDeformMorph, len(names))
	var maxD float64
	for k, name := range names {
		stats[k].Name = name
		for i := range verts {
			if w := targets[k][i].World; w > 1e-9 {
				stats[k].Vertices++
				stats[k].MaxDisplacement = max(stats[k].MaxDisplacement, w)
			}
		}
		maxD = max(maxD, stats[k].MaxDisplacement)
		stats[k].MaxDisplacement = SdefRound(stats[k].MaxDisplacement)
	}

	// Group the vertices by drawable and part.
	type partKey struct {
		D  *scenemodel.Drawable `json:"-" yaml:"-" xml:"-"`
		Pi int                  `json:"-" yaml:"-" xml:"-"`
	}
	first := map[partKey]int{}
	var order []*scenemodel.Drawable
	seen := map[*scenemodel.Drawable]bool{}
	for i := range verts {
		k := partKey{verts[i].D, verts[i].Pi}
		if _, ok := first[k]; !ok {
			first[k] = i
		}
		if !seen[verts[i].D] {
			seen[verts[i].D] = true
			order = append(order, verts[i].D)
		}
	}
	for _, d := range order {
		existing := d.MorphTargetNames()
		for _, name := range names {
			if slices.Contains(existing, name) {
				return nil, 0, fmt.Errorf("%s already has a morph target named %q", scenecore3.DrawableLabel(d), name)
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
			hasN := ok && verts[start].HasN
			for k, name := range names {
				mt := scenemodel.MorphTarget{Name: name, Positions: make([]math3d.Vec3, n)}
				if hasN {
					mt.Normals = make([]math3d.Vec3, n)
				}
				if ok {
					for v := range n {
						o := targets[k][start+v]
						mt.Positions[v] = o.Pos
						if hasN {
							mt.Normals[v] = o.Nrm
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
func sdefClip(bound, target *scenemodel.Built, tgt *SdefTarget, verts []SdefVertex, opts SurfaceDeformOptions, rep *SurfaceDeformReport) error {
	if opts.FPS <= 0 {
		return fmt.Errorf("fps must be positive, got %d", opts.FPS)
	}
	opts.Clip = scenecore3.ResolveClip(target, opts.Clip)
	dur, ok := scenecore5.GLTFClipDuration(target, opts.Clip)
	if !ok {
		return fmt.Errorf("the target has no embedded clip %q", opts.Clip)
	}
	for _, mc := range func() []scenefbx.ModelClip { c, _ := scenefbx.ModelClips(bound, 30); return c }() {
		if mc.Animation.Name == opts.Clip {
			return fmt.Errorf("the mesh already has a clip named %q", opts.Clip)
		}
	}
	for _, sv := range verts {
		if scenecore2.PartSkinned(sv.D, &sv.D.Parts[sv.Pi]) {
			rep.Warnings = append(rep.Warnings, "the mesh is skinned: its frame morph targets add to its own skinning, so bind an unskinned mesh or play the clip without its skeleton")
			break
		}
	}
	frames := scenecore2.FramesWithin(dur, float64(opts.FPS)) + 1
	restore := scenecore5.SnapshotNodeLocals(target)
	defer restore()
	names := make([]string, frames)
	times := make([]float32, frames)
	var outs [][]SdefMorphOut
	for f := range frames {
		ts := min(float64(f)/float64(opts.FPS), dur)
		if _, err := scenecore5.PoseGLTFClip(target, opts.Clip, ts); err != nil {
			return err
		}
		def := SdefWorldPositions(tgt.Parts, tgt.N, true)
		outs = append(outs, SdefMorphTargets(verts, tgt, def, opts.Strength, nil))
		names[f] = fmt.Sprintf("%s_%03d", opts.Clip, f)
		times[f] = float32(ts)
	}
	if frames > 1 && times[frames-1] <= times[frames-2] {
		// The last frame landed on the clip's end within rounding of the one before.
		frames--
		names, times, outs = names[:frames], times[:frames], outs[:frames]
	}
	morphs, maxD, err := SdefWriteMorphs(bound, verts, names, outs)
	if err != nil {
		return err
	}
	rep.Morphs, rep.MaxDisplacement, rep.Frames = morphs, maxD, frames

	anim := &scenemodel.GLBAnimation{Name: opts.Clip, Times: times}
	seen := map[*scenemodel.Drawable]bool{}
	for _, sv := range verts {
		d := sv.D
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

func SdefVec(v math3d.Vec3) [3]float64 {
	return [3]float64{float64(v.X), float64(v.Y), float64(v.Z)}
}

func SdefF32(v [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])}
}

func SdefNormalize(v [3]float64) ([3]float64, bool) {
	l := scenesculpt.Norm3(v)
	if l <= 1e-20 || math.IsNaN(l) || math.IsInf(l, 0) {
		return v, false
	}
	return scenesculpt.Scale3(v, 1/l), true
}

// sdefMat3 returns the upper 3x3 of column-major m as rows.
func SdefMat3(m math3d.Mat4) [3][3]float64 {
	var r [3][3]float64
	for i := range 3 {
		for j := range 3 {
			r[i][j] = float64(m[j*4+i])
		}
	}
	return r
}

func SdefMulVec(m [3][3]float64, v [3]float64) [3]float64 {
	return [3]float64{scenecore3.Dot3(m[0], v), scenecore3.Dot3(m[1], v), scenecore3.Dot3(m[2], v)}
}

// sdefMulVecT returns m transposed times v.
func SdefMulVecT(m [3][3]float64, v [3]float64) [3]float64 {
	return [3]float64{
		m[0][0]*v[0] + m[1][0]*v[1] + m[2][0]*v[2],
		m[0][1]*v[0] + m[1][1]*v[1] + m[2][1]*v[2],
		m[0][2]*v[0] + m[1][2]*v[1] + m[2][2]*v[2],
	}
}

func SdefInverse(m [3][3]float64) ([3][3]float64, bool) {
	c0 := scenecore3.Cross3(m[1], m[2])
	det := scenecore3.Dot3(m[0], c0)
	if math.Abs(det) < scenecore2.SkinSingularDet || math.IsNaN(det) {
		return m, false
	}
	c1 := scenecore3.Cross3(m[2], m[0])
	c2 := scenecore3.Cross3(m[0], m[1])
	inv := 1 / det
	// The inverse's columns are the cofactor rows over the determinant.
	var r [3][3]float64
	for i := range 3 {
		r[i] = [3]float64{c0[i] * inv, c1[i] * inv, c2[i] * inv}
	}
	return r, true
}

func SdefRound(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
