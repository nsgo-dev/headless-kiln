package sceneface

import (
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenebodyshapes"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/surface/scenesurfacedeform"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// JoinShapeOptions configures JoinMorphShapes.
type JoinShapeOptions struct {
	// Names names the morph target each source becomes, in source order.
	Names []string
	// MatchPosition pairs each base vertex with the nearest source vertex, which must lie within Tolerance, instead of requiring the same parts and vertex order.
	MatchPosition bool
	Tolerance     float64
	// Normals also writes NORMAL deltas where both meshes have normals.
	Normals bool
	// Scale multiplies the deltas; 0 is 1.
	Scale float64
	// DropExisting removes the morph targets b already has.
	DropExisting bool
}

// JoinedShape is one morph target JoinMorphShapes added.
type JoinedShape struct {
	Name     string  `json:"name"`
	Vertices int     `json:"vertices"`
	MaxDelta float64 `json:"maxDelta"`
	// MaxMatchDist is the farthest a base vertex lay from its source vertex under position matching.
	MaxMatchDist float64 `json:"maxMatchDist,omitempty"`
}

// JoinShapeReport summarises JoinMorphShapes.
type JoinShapeReport struct {
	Match  string        `json:"match"`
	Shapes []JoinedShape `json:"shapes"`
	// Dropped are the morph targets DropExisting removed.
	Dropped []string `json:"dropped,omitempty"`
}

// joinPart is one visible part with its vertices' rest matrices and world positions.
type joinPart struct {
	dp  scenecore3.DrawablePart
	m   []math3d.Mat4
	pos [][3]float64
}

func joinParts(b *scenemodel.Built) []joinPart {
	jms := map[*scenemodel.Skin][]math3d.Mat4{}
	var out []joinPart
	for _, dp := range scenecore5.VisibleDrawableParts(b) {
		p := &dp.D.Parts[dp.Pi]
		mf := scenecore5.RestVertexMatrices(dp.D, p, jms)
		jp := joinPart{dp: dp, m: make([]math3d.Mat4, len(p.Mesh.Positions)), pos: make([][3]float64, len(p.Mesh.Positions))}
		for v, pos := range p.Mesh.Positions {
			jp.m[v] = mf(v)
			jp.pos[v] = mat4Point64(jp.m[v], pos)
		}
		out = append(out, jp)
	}
	return out
}

// JoinMorphShapes is Blender's Join as Shapes: every source, the base deformed, becomes a morph target on b whose delta at weight 1 moves each base vertex to where the source holds it at rest. Deltas are carried into each part's own space, its node's for a rigid part and its skin's bind space for a skinned one. A drawable the source does not move gets no target.
func JoinMorphShapes(b *scenemodel.Built, sources []*scenemodel.Built, opts JoinShapeOptions) (JoinShapeReport, error) {
	rep := JoinShapeReport{Match: "index"}
	if opts.MatchPosition {
		rep.Match = "position"
	}
	if len(sources) == 0 || len(sources) != len(opts.Names) {
		return rep, errors.New("join needs one name per source")
	}
	base := joinParts(b)
	if len(base) == 0 {
		return rep, errors.New("the model has no visible vertices")
	}
	scale := opts.Scale
	if scale == 0 {
		scale = 1
	}
	if opts.DropExisting {
		var err error
		if rep.Dropped, err = stripMorphTargets(b); err != nil {
			return rep, err
		}
	}
	for si, src := range sources {
		name := opts.Names[si]
		shape := JoinedShape{Name: name}
		sp := joinParts(src)
		// srcOf returns the source part and vertex that base part i's vertex v takes its position from.
		var srcOf func(i, v int) (int, int)
		if opts.MatchPosition {
			var pos [][3]float64
			var at [][2]int
			for k, jp := range sp {
				for v := range jp.pos {
					pos = append(pos, jp.pos[v])
					at = append(at, [2]int{k, v})
				}
			}
			if len(pos) == 0 {
				return rep, fmt.Errorf("source %q has no visible vertices", name)
			}
			grid := newPointGrid(pos, nil)
			match := make([][][2]int, len(base))
			unmatched := 0
			for i, jp := range base {
				match[i] = make([][2]int, len(jp.pos))
				for v, q := range jp.pos {
					k, d := grid.Nearest(q, [3]float64{}, false)
					if d > opts.Tolerance {
						unmatched++
					}
					shape.MaxMatchDist = max(shape.MaxMatchDist, d)
					match[i][v] = at[k]
				}
			}
			if unmatched > 0 {
				return rep, fmt.Errorf("source %q: %d of the model's vertices have no source vertex within %g m (nearest up to %.6g m); raise -tolerance or give a source with the model's vertices", name, unmatched, opts.Tolerance, shape.MaxMatchDist)
			}
			srcOf = func(i, v int) (int, int) { return match[i][v][0], match[i][v][1] }
		} else {
			if len(sp) != len(base) {
				return rep, fmt.Errorf("source %q has %d visible mesh parts, the model %d; join needs the model deformed with the same meshes in the same order, or -match position", name, len(sp), len(base))
			}
			for i := range base {
				if nb, ns := len(base[i].pos), len(sp[i].pos); nb != ns {
					return rep, fmt.Errorf("source %q: part %d of %s has %d vertices, the model's part %d of %s %d; join needs the same vertex count and order, or -match position", name, sp[i].dp.Pi, scenecore3.DrawableLabel(sp[i].dp.D), ns, base[i].dp.Pi, scenecore3.DrawableLabel(base[i].dp.D), nb)
				}
			}
			srcOf = func(i, v int) (int, int) { return i, v }
		}

		byDrawable := map[*scenemodel.Drawable][][]scenemodel.MorphTarget{}
		var order []*scenemodel.Drawable
		moved := map[*scenemodel.Drawable]bool{}
		for i, jp := range base {
			p := &jp.dp.D.Parts[jp.dp.Pi]
			n := len(p.Mesh.Positions)
			t := scenemodel.MorphTarget{Name: name, Positions: make([]math3d.Vec3, n)}
			if opts.Normals && len(p.Mesh.Normals) == n {
				t.Normals = make([]math3d.Vec3, n)
			}
			for v := range n {
				k, sv := srcOf(i, v)
				q := &sp[k].dp.D.Parts[sp[k].dp.Pi]
				var dl [3]float64
				if jp.m[v] == sp[k].m[sv] {
					// The same placement: the delta is the local difference, exact to float32.
					dl = scenecore3.Sub3(scenesurfacedeform.SdefVec(q.Mesh.Positions[sv]), scenesurfacedeform.SdefVec(p.Mesh.Positions[v]))
				} else {
					inv, ok := scenesurfacedeform.SdefInverse(scenesurfacedeform.SdefMat3(jp.m[v]))
					if !ok {
						return rep, fmt.Errorf("part %d of %s: vertex %d has a singular rest matrix", jp.dp.Pi, scenecore3.DrawableLabel(jp.dp.D), v)
					}
					dl = scenesurfacedeform.SdefMulVec(inv, scenecore3.Sub3(sp[k].pos[sv], jp.pos[v]))
				}
				if scale != 1 {
					dl = [3]float64{dl[0] * scale, dl[1] * scale, dl[2] * scale}
				}
				t.Positions[v] = scenesurfacedeform.SdefF32(dl)
				if w := scenesculpt.Norm3(scenecore3.Sub3(sp[k].pos[sv], jp.pos[v])) * math.Abs(scale); w > 1e-9 {
					shape.Vertices++
					shape.MaxDelta = max(shape.MaxDelta, w)
				}
				if t.Normals != nil && len(q.Mesh.Normals) == len(q.Mesh.Positions) {
					if nw, ok := scenecore3.NormalToWorld(sp[k].m[sv], q.Mesh.Normals[sv]); ok {
						nl := jp.m[v].Mat3().Transpose().MulVec3(nw).Norm()
						if d := nl.Sub(p.Mesh.Normals[v].Norm()); float64(d.Len()) > 1e-6 {
							t.Normals[v] = d.Scale(float32(scale))
						}
					}
				}
			}
			d := jp.dp.D
			if _, ok := byDrawable[d]; !ok {
				order = append(order, d)
				byDrawable[d] = make([][]scenemodel.MorphTarget, len(d.Parts))
			}
			byDrawable[d][jp.dp.Pi] = []scenemodel.MorphTarget{t}
			if slices.ContainsFunc(t.Positions, func(v math3d.Vec3) bool { return v != (math3d.Vec3{}) }) {
				moved[d] = true
			}
		}
		if shape.Vertices == 0 {
			return rep, fmt.Errorf("source %q moves no vertex of the model", name)
		}
		for _, d := range order {
			if !moved[d] {
				continue
			}
			if err := scenemesh.AppendMorphTargets(d, byDrawable[d]); err != nil {
				return rep, err
			}
		}
		shape.MaxDelta = scenescatter.Round6(shape.MaxDelta)
		shape.MaxMatchDist = scenescatter.Round6(shape.MaxMatchDist)
		rep.Shapes = append(rep.Shapes, shape)
	}
	return rep, nil
}

// TransferShapeOptions configures TransferMorphShapes.
type TransferShapeOptions struct {
	// Shapes limits the transfer to these source morph targets; empty takes all.
	Shapes []string
	// BindMaxDist leaves target vertices farther than it from the source unbound and unmoved; 0 binds every vertex.
	BindMaxDist float64
	// BoneOffsets are, by source morph target, the bone offsets that play with it, such as a body length slider's: the transfer follows the source's whole motion, its morph target and the offsets on its joints, and leaves out of each written target what the same offsets on the target's own joints, by name, already move it by.
	BoneOffsets map[string][]scenebodyshapes.BodyBoneOffset
}

// TransferredShape is one morph target TransferMorphShapes wrote, with its largest and mean world displacement over the bound vertices.
type TransferredShape struct {
	Name      string  `json:"name"`
	Vertices  int     `json:"vertices"`
	MaxDelta  float64 `json:"maxDelta"`
	MeanDelta float64 `json:"meanDelta"`
}

// TransferShapeReport summarises TransferMorphShapes.
type TransferShapeReport struct {
	Vertices        int                `json:"vertices"`
	BoundVertices   int                `json:"boundVertices"`
	UnboundVertices int                `json:"unboundVertices"`
	SourceTriangles int                `json:"sourceTriangles"`
	Shapes          []TransferredShape `json:"shapes"`
}

// TransferMorphShapes is Blender's Transfer Shape Key across topologies: it binds the visible vertices of dst to the surface of src at rest as SurfaceDeform does, evaluates each chosen morph target of src at weight 1, and writes what the bound mesh does then as a same-named morph target on dst, after the targets dst already has.
func TransferMorphShapes(dst, src *scenemodel.Built, opts TransferShapeOptions) (TransferShapeReport, error) {
	rep, _, err := InternalTransferMorphShapes(dst, src, opts)
	return rep, err
}

// shapeTransfer is where a transfer leaves both meshes with each carried target at weight 1, its bone offsets included: the source's visible vertices and triangles, and the bound mesh's visible vertices, in visibleDrawableParts order.
type shapeTransfer struct {
	Tgt   *scenesurfacedeform.SdefTarget `json:"-" yaml:"-" xml:"-"`
	Names []string                       `json:"-" yaml:"-" xml:"-"`
	Src   [][][3]float64
	Dst   [][][3]float64
	Rest  [][3]float64 `json:"-" yaml:"-" xml:"-"`
}

func InternalTransferMorphShapes(dst, src *scenemodel.Built, opts TransferShapeOptions) (TransferShapeReport, *shapeTransfer, error) {
	var rep TransferShapeReport
	tgt, err := scenesurfacedeform.NewSDefTarget(src)
	if err != nil {
		return rep, nil, fmt.Errorf("source: %w", err)
	}
	rep.SourceTriangles = len(tgt.Tris)
	names, deformed := scenesurfacedeform.SdefTargetMorphs(tgt)
	if len(names) == 0 {
		return rep, nil, errors.New("the source has no morph targets")
	}
	if len(opts.Shapes) > 0 {
		var keepN []string
		var keepD [][][3]float64
		for _, want := range opts.Shapes {
			k := slices.Index(names, want)
			if k < 0 {
				return rep, nil, fmt.Errorf("the source has no morph target %q (it has %v)", want, names)
			}
			keepN, keepD = append(keepN, names[k]), append(keepD, deformed[k])
		}
		names, deformed = keepN, keepD
	}
	verts, err := scenesurfacedeform.SdefBindMesh(dst, tgt, scenesurfacedeform.SurfaceDeformOptions{Falloff: scenesurfacedeform.DefaultSurfaceDeformFalloff, BindMaxDist: opts.BindMaxDist})
	if err != nil {
		return rep, nil, err
	}
	rep.Vertices = len(verts)
	for i := range verts {
		if verts[i].Binds != nil {
			rep.BoundVertices++
		}
	}
	rep.UnboundVertices = rep.Vertices - rep.BoundVertices
	st := &shapeTransfer{Tgt: tgt, Names: names, Rest: make([][3]float64, len(verts))}
	for i := range verts {
		st.Rest[i] = verts[i].P
	}
	outs := make([][]scenesurfacedeform.SdefMorphOut, len(names))
	for k, def := range deformed {
		// The bone offsets move both meshes before the morph targets add to them.
		var less [][3]float64
		if offs := opts.BoneOffsets[names[k]]; len(offs) > 0 {
			restore := applyBoneOffsets(offs, src, dst)
			moved := scenesurfacedeform.SdefWorldPositions(tgt.Parts, tgt.N, false)
			less = scenesurfacedeform.SdefWorldPositions(scenecore5.VisibleDrawableParts(dst), len(verts), false)
			restore()
			for v := range def {
				def[v] = scenecore1.Add3(moved[v], scenecore3.Sub3(def[v], tgt.Rest[v]))
			}
			for i := range less {
				less[i] = scenecore3.Sub3(less[i], verts[i].P)
			}
		}
		outs[k] = scenesurfacedeform.SdefMorphTargets(verts, tgt, def, 1, less)
		final := make([][3]float64, len(verts))
		for i := range verts {
			switch {
			case verts[i].Binds != nil:
				final[i] = scenecore1.Add3(verts[i].P, outs[k][i].Disp)
			case less != nil:
				final[i] = scenecore1.Add3(verts[i].P, less[i])
			default:
				final[i] = verts[i].P
			}
		}
		st.Src, st.Dst = append(st.Src, def), append(st.Dst, final)
	}
	stats, _, err := scenesurfacedeform.SdefWriteMorphs(dst, verts, names, outs)
	if err != nil {
		return rep, nil, err
	}
	for k, st := range stats {
		ts := TransferredShape{Name: st.Name, Vertices: st.Vertices, MaxDelta: st.MaxDisplacement}
		if rep.BoundVertices > 0 {
			var sum float64
			for i := range verts {
				if verts[i].Binds != nil {
					sum += outs[k][i].World
				}
			}
			ts.MeanDelta = scenescatter.Round6(sum / float64(rep.BoundVertices))
		}
		rep.Shapes = append(rep.Shapes, ts)
	}
	return rep, st, nil
}

// applyBoneOffsets adds offs to the rest local translations of the nodes of every model in bs named as their joints, and returns what puts them back.
func applyBoneOffsets(offs []scenebodyshapes.BodyBoneOffset, bs ...*scenemodel.Built) func() {
	by := map[string][3]float64{}
	for _, o := range offs {
		by[o.Joint] = o.Translation
	}
	saved := map[*scene3d.Node]math3d.Vec3{}
	for _, b := range bs {
		for _, l := range b.Layers {
			l.Walk(func(n *scene3d.Node) bool {
				if t, ok := by[n.Name]; ok {
					if _, done := saved[n]; !done {
						saved[n] = n.Local.Pos
						n.SetPosition(n.Local.Pos.Add(scenesurfacedeform.SdefF32(t)))
					}
				}
				return true
			})
		}
	}
	return func() {
		for n, p := range saved {
			n.SetPosition(p)
		}
	}
}

// ShapePose is a moment of an embedded glTF clip.
type ShapePose struct {
	Clip string  `json:"clip"`
	Time float64 `json:"time"`
}

// FromPoseReport summarises ShapeFromPose.
type FromPoseReport struct {
	Name       string     `json:"name"`
	Pose       ShapePose  `json:"pose"`
	RelativeTo *ShapePose `json:"relativeTo,omitempty"`
	Vertices   int        `json:"vertices"`
	MaxDelta   float64    `json:"maxDelta"`
}

// ShapeFromPose is Blender's Apply as Shape Key on an Armature modifier: it adds to b a morph target named name that, at weight 1 with the rig at rest, puts every visible vertex where pose skins it, or, with relativeTo, moves it by how far pose moves it beyond relativeTo, in each part's rest space. NORMAL deltas follow where the mesh has normals. b's pose is left at rest.
func ShapeFromPose(b *scenemodel.Built, name string, pose ShapePose, relativeTo *ShapePose) (FromPoseReport, error) {
	rep := FromPoseReport{Name: name, Pose: pose, RelativeTo: relativeTo}
	for _, ps := range []*ShapePose{&pose, relativeTo} {
		if ps == nil {
			continue
		}
		dur, ok := scenecore5.GLTFClipDuration(b, ps.Clip)
		if !ok {
			return rep, fmt.Errorf("the model has no embedded clip %q", ps.Clip)
		}
		if ps.Time < 0 || ps.Time > dur+1e-6 {
			return rep, fmt.Errorf("time %g s is outside clip %q (0..%g s)", ps.Time, ps.Clip, dur)
		}
		ps.Time = min(ps.Time, dur)
	}
	rep.Pose = pose
	pb, err := bakePoseShape(b, name, clipPoser(b, &pose), clipPoser(b, relativeTo))
	if err != nil {
		return rep, err
	}
	if pb.vertices == 0 {
		return rep, errors.New("the pose moves no vertex")
	}
	if err := pb.Add(); err != nil {
		return rep, err
	}
	rep.Vertices, rep.MaxDelta = pb.vertices, scenescatter.Round6(pb.maxDelta)
	return rep, nil
}

// clipPoser returns the poser that puts b's nodes at ps, or nil, the rest pose, for nil.
func clipPoser(b *scenemodel.Built, ps *ShapePose) func() error {
	if ps == nil {
		return nil
	}
	return func() error {
		_, err := scenecore5.PoseGLTFClip(b, ps.Clip, ps.Time)
		return err
	}
}

// poseBake is one pose baked by bakePoseShape and not yet added: the morph target it gives each visible part, how far it moves each vertex in world space, and how many vertices it moves.
type poseBake struct {
	rest     []joinPart
	targets  []scenemodel.MorphTarget
	moved    [][]float64
	vertices int
	maxDelta float64
}

// bakePoseShape computes the morph target named name that moves every visible vertex of b from where relativeTo skins it to where pose skins it, in each part's rest space, with NORMAL deltas where the mesh has normals. A poser sets node locals from rest; nil is the rest pose. b's pose is left at rest.
func bakePoseShape(b *scenemodel.Built, name string, pose, relativeTo func() error) (poseBake, error) {
	pb := poseBake{rest: joinParts(b)}
	rest := pb.rest
	if len(rest) == 0 {
		return pb, errors.New("the model has no visible vertices")
	}
	restore := scenecore5.SnapshotNodeLocals(b)
	defer restore()
	// posed returns every rest part's vertices in world space and their unit world normals under poser, or at rest for nil.
	posed := func(poser func() error) ([][][3]float64, [][]math3d.Vec3, error) {
		restore()
		if poser != nil {
			if err := poser(); err != nil {
				return nil, nil, err
			}
		}
		jms := map[*scenemodel.Skin][]math3d.Mat4{}
		pos := make([][][3]float64, len(rest))
		nrm := make([][]math3d.Vec3, len(rest))
		for i, jp := range rest {
			p := &jp.dp.D.Parts[jp.dp.Pi]
			mf := scenecore6.PosedVertexMatrices(jp.dp.D, jp.dp.Pi, jms)
			if poser == nil {
				mf = func(v int) math3d.Mat4 { return jp.m[v] }
			}
			n := len(p.Mesh.Positions)
			pos[i] = make([][3]float64, n)
			if len(p.Mesh.Normals) == n {
				nrm[i] = make([]math3d.Vec3, n)
			}
			for v := range n {
				m := mf(v)
				pos[i][v] = mat4Point64(m, p.Mesh.Positions[v])
				if nrm[i] != nil {
					if w, ok := scenecore3.NormalToWorld(m, p.Mesh.Normals[v]); ok {
						nrm[i][v] = w
					}
				}
			}
		}
		return pos, nrm, nil
	}
	pp, pn, err := posed(pose)
	if err != nil {
		return pb, err
	}
	rp, rn, err := posed(relativeTo)
	if err != nil {
		return pb, err
	}
	restore()

	pb.targets = make([]scenemodel.MorphTarget, len(rest))
	pb.moved = make([][]float64, len(rest))
	for i, jp := range rest {
		p := &jp.dp.D.Parts[jp.dp.Pi]
		n := len(p.Mesh.Positions)
		t := scenemodel.MorphTarget{Name: name, Positions: make([]math3d.Vec3, n)}
		if pn[i] != nil {
			t.Normals = make([]math3d.Vec3, n)
		}
		pb.moved[i] = make([]float64, n)
		for v := range n {
			m := jp.m[v]
			r3 := scenesurfacedeform.SdefMat3(m)
			inv, ok := scenesurfacedeform.SdefInverse(r3)
			if !ok {
				return pb, fmt.Errorf("part %d of %s: vertex %d has a singular rest matrix", jp.dp.Pi, scenecore3.DrawableLabel(jp.dp.D), v)
			}
			// toRest takes a world point back through the vertex's rest matrix.
			tr := [3]float64{float64(m[12]), float64(m[13]), float64(m[14])}
			toRest := func(w [3]float64) [3]float64 { return scenesurfacedeform.SdefMulVec(inv, scenecore3.Sub3(w, tr)) }
			dl := scenecore3.Sub3(toRest(pp[i][v]), toRest(rp[i][v]))
			t.Positions[v] = scenesurfacedeform.SdefF32(dl)
			w := scenesculpt.Norm3(scenecore3.Sub3(pp[i][v], rp[i][v]))
			pb.moved[i][v] = w
			if w > 1e-9 {
				pb.vertices++
				pb.maxDelta = max(pb.maxDelta, w)
			}
			if t.Normals != nil {
				// A world normal comes back to rest space by the transpose of the rest matrix.
				back := func(w math3d.Vec3) [3]float64 {
					u, _ := scenesurfacedeform.SdefNormalize(scenesurfacedeform.SdefMulVecT(r3, scenesurfacedeform.SdefVec(w)))
					return u
				}
				if d := scenecore3.Sub3(back(pn[i][v]), back(rn[i][v])); scenesculpt.Norm3(d) > 1e-6 {
					t.Normals[v] = scenesurfacedeform.SdefF32(d)
				}
			}
		}
		pb.targets[i] = t
	}
	return pb, nil
}

// add appends the baked target to every drawable it moves, after the targets the drawable already has.
func (pb poseBake) Add() error {
	byDrawable := map[*scenemodel.Drawable][][]scenemodel.MorphTarget{}
	var order []*scenemodel.Drawable
	moved := map[*scenemodel.Drawable]bool{}
	for i, jp := range pb.rest {
		d := jp.dp.D
		if _, ok := byDrawable[d]; !ok {
			order = append(order, d)
			byDrawable[d] = make([][]scenemodel.MorphTarget, len(d.Parts))
		}
		t := pb.targets[i]
		byDrawable[d][jp.dp.Pi] = []scenemodel.MorphTarget{t}
		if slices.ContainsFunc(t.Positions, func(v math3d.Vec3) bool { return v != (math3d.Vec3{}) }) {
			moved[d] = true
		}
	}
	for _, d := range order {
		if !moved[d] {
			continue
		}
		if err := scenemesh.AppendMorphTargets(d, byDrawable[d]); err != nil {
			return err
		}
	}
	return nil
}

// PadMorphWeightChannels extends every weights key of anims whose node draws a drawable of b with zeros up to the drawable's morph target count, so clips written before targets were added keep them at 0.
func PadMorphWeightChannels(b *scenemodel.Built, anims []scenemodel.GLBAnimation) {
	counts := map[*scene3d.Node]int{}
	for _, d := range b.Drawables {
		if d != nil && d.Node != nil {
			counts[d.Node] = max(counts[d.Node], len(d.MorphWeights()))
		}
	}
	for ai := range anims {
		for ci := range anims[ai].Channels {
			ch := &anims[ai].Channels[ci]
			n, ok := counts[ch.Node]
			if ch.Path != scenemodel.GLBPathWeights || !ok {
				continue
			}
			for k, w := range ch.Weights {
				if len(w) < n {
					ch.Weights[k] = append(slices.Clone(w), make([]float32, n-len(w))...)
				}
			}
		}
	}
}

// mat4Point64 transforms p by m in float64.
func mat4Point64(m math3d.Mat4, p math3d.Vec3) [3]float64 {
	x, y, z := float64(p.X), float64(p.Y), float64(p.Z)
	var out [3]float64
	for i := range 3 {
		out[i] = float64(m[i])*x + float64(m[4+i])*y + float64(m[8+i])*z + float64(m[12+i])
	}
	return out
}
