package scenevertex

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"path"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/modelfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore7"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// B-Bone handle modes, after Blender's Bendy Bones handle types; every mode takes its handles from the bone's parent and its tail child.
const (
	// BBoneHandleAuto uses a neighbour only when it is connected (the parent's tail is this head, the child's head this tail), aiming the handle along the neighbour's far end.
	BBoneHandleAuto = "auto"
	// BBoneHandleAbsolute aims the handles at the neighbours' far ends whether or not they are connected.
	BBoneHandleAbsolute = "absolute"
	// BBoneHandleTangent aims each handle along the neighbour bone's own direction.
	BBoneHandleTangent = "tangent"
)

const (
	// DefaultBBoneSegments is the default number of B-Bone segments.
	DefaultBBoneSegments = 4
	// MaxBBoneSegments is Blender's segment limit.
	MaxBBoneSegments = 32
	// DefaultBBoneFPS is the default rate segment clips are sampled at between source keys.
	DefaultBBoneFPS = 30
)

// ErrBBoneInput marks a request the model cannot satisfy as asked: no joint matches a pattern, a pattern is malformed, or a bone is already split.
var ErrBBoneInput = errors.New("bbone")

// BBoneOptions configures SplitBBones.
type BBoneOptions struct {
	// Bones holds path.Match patterns for the skin joints to split.
	Bones []string
	// Segments is the B-Bone segment count; each bone gets Segments+1 joints, one at every segment boundary from head to tail.
	Segments int
	// Handle is auto, absolute or tangent.
	Handle string
	// EaseIn and EaseOut scale the head and tail handle lengths, 1 being Blender's default circle-like handle.
	EaseIn, EaseOut float64
	// RollIn and RollOut twist the head and tail in degrees, interpolated along the segments, added on top of the rest pose like a pose bone's Roll In and Roll Out.
	RollIn, RollOut float64
	// ScaleIn and ScaleOut scale the segment thickness (local X and Z) at the head and tail, added on top of the rest pose.
	ScaleIn, ScaleOut float64
	// FPS samples retargeted clips between source keys; 0 keeps the source key times only.
	FPS float64
}

// DefaultBBoneOptions returns Blender's B-Bone defaults with DefaultBBoneSegments segments.
func DefaultBBoneOptions() BBoneOptions {
	return BBoneOptions{
		Segments: DefaultBBoneSegments,
		Handle:   BBoneHandleAuto,
		EaseIn:   1,
		EaseOut:  1,
		ScaleIn:  1,
		ScaleOut: 1,
		FPS:      DefaultBBoneFPS,
	}
}

// BBoneBoneReport describes one split bone.
type BBoneBoneReport struct {
	Bone   string  `json:"bone"`
	Prev   string  `json:"prev,omitempty"`
	Next   string  `json:"next,omitempty"`
	Length float64 `json:"length"`
	// Joints are the new segment joints from head to tail.
	Joints []string `json:"joints"`
	// Vertices counts the vertices whose weight on the bone moved to its segment joints.
	Vertices int `json:"vertices"`
	// MaxWeightChange is the largest change of any one influence the four-influence cap forced on those vertices.
	MaxWeightChange float64  `json:"maxWeightChange"`
	Clips           []string `json:"clips,omitempty"`
}

// BBoneReport summarizes SplitBBones.
type BBoneReport struct {
	Segments           int               `json:"segments"`
	Handle             string            `json:"handle"`
	Bones              []BBoneBoneReport `json:"bones"`
	JointsAdded        int               `json:"jointsAdded"`
	TotalBones         int               `json:"totalBones"`
	VerticesReweighted int               `json:"verticesReweighted"`
	// VerticesCapped counts vertices that ended with more than four influences and lost their weakest.
	VerticesCapped  int     `json:"verticesCapped"`
	MaxWeightChange float64 `json:"maxWeightChange"`
	ClipsRetargeted int     `json:"clipsRetargeted"`
	KeysWritten     int     `json:"keysWritten"`
}

// NormalizeBBoneOptions trims the bone patterns and checks every option, wrapping ErrBBoneInput.
func NormalizeBBoneOptions(o *BBoneOptions) error {
	var pats []string
	for _, p := range o.Bones {
		if p = strings.TrimSpace(p); p == "" {
			continue
		}
		if _, err := path.Match(p, ""); err != nil {
			return fmt.Errorf("%w: bone pattern %q: %v", ErrBBoneInput, p, err)
		}
		pats = append(pats, p)
	}
	if len(pats) == 0 {
		return fmt.Errorf("%w: -joints needs at least one bone name or pattern", ErrBBoneInput)
	}
	o.Bones = pats
	if o.Segments < 2 || o.Segments > MaxBBoneSegments {
		return fmt.Errorf("%w: -segments must be between 2 and %d, got %d", ErrBBoneInput, MaxBBoneSegments, o.Segments)
	}
	switch o.Handle {
	case "":
		o.Handle = BBoneHandleAuto
	case BBoneHandleAuto, BBoneHandleAbsolute, BBoneHandleTangent:
	default:
		return fmt.Errorf("%w: -handle must be auto, absolute or tangent, got %q", ErrBBoneInput, o.Handle)
	}
	for _, f := range []struct {
		name   string
		v      float64
		lo, hi float64
	}{
		{"-ease-in", o.EaseIn, -5, 5},
		{"-ease-out", o.EaseOut, -5, 5},
		{"-roll-in", o.RollIn, -3600, 3600},
		{"-roll-out", o.RollOut, -3600, 3600},
		{"-scale-in", o.ScaleIn, 1e-3, 100},
		{"-scale-out", o.ScaleOut, 1e-3, 100},
		{"-fps", o.FPS, 0, 1000},
	} {
		if math.IsNaN(f.v) || f.v < f.lo || f.v > f.hi {
			return fmt.Errorf("%w: %s must be in [%g, %g], got %g", ErrBBoneInput, f.name, f.lo, f.hi, f.v)
		}
	}
	return nil
}

// SplitBBones turns every skin joint matching opts.Bones into a bendy bone for engines that only skin rigid joints: it adds opts.Segments+1 joints under the bone, one at each segment boundary from head to tail, laid along the bone's B-Bone curve as Blender shapes it (see the Bendy Bones page of the Blender manual), and moves each vertex's weight on the bone to the two boundary joints around the vertex's rest position along the bone. The joints rest on the rest-pose curve and are bound there, so the rest pose skins as before; every clip that moves the bone or its tail child gets baked tracks for them, sampled at the source keys and at opts.FPS between them, so the skin bends with the curve.
func SplitBBones(glb []byte, opts BBoneOptions) ([]byte, BBoneReport, error) {
	var rep BBoneReport
	if err := NormalizeBBoneOptions(&opts); err != nil {
		return nil, rep, err
	}
	doc, err := modelfile.Load(glb, nil)
	if err != nil {
		return nil, rep, fmt.Errorf("bbone: %w", err)
	}
	if len(doc.Skins) == 0 {
		return nil, rep, errors.New("bbone: model has no skins")
	}
	ed, err := scenecore8.NewGLBEditor(glb)
	if err != nil {
		return nil, rep, fmt.Errorf("bbone: %w", err)
	}
	if len(doc.Nodes) != len(ed.Nodes) || len(doc.Animations) != len(ed.Animations) || len(doc.Meshes) != len(ed.Meshes) {
		return nil, rep, errors.New("bbone: decoded document does not match the file's nodes, meshes or animations")
	}

	inSkin := ed.SkinJointMask()
	var selected []int
	for _, p := range opts.Bones {
		hit := false
		for i := range ed.Nodes {
			if !inSkin[i] {
				continue
			}
			if ok, _ := path.Match(p, ed.NodeName(i)); ok {
				hit = true
				if !slices.Contains(selected, i) {
					selected = append(selected, i)
				}
			}
		}
		if !hit {
			return nil, rep, fmt.Errorf("%w: no skin joint matches %q", ErrBBoneInput, p)
		}
	}
	slices.Sort(selected)

	names := map[string]bool{}
	for i := range ed.Nodes {
		names[ed.NodeName(i)] = true
	}
	parents := ed.ParentMap()
	locals := ed.LocalTransforms()
	worlds := ed.WorldMatrices()

	rigs := make([]*bboneRig, 0, len(selected))
	for _, b := range selected {
		r := newBBoneRig(ed, b, parents, locals, inSkin, opts)
		r.prevSplit = r.parent >= 0 && slices.Contains(selected, r.parent)
		r.nextSplit = r.child >= 0 && slices.Contains(selected, r.child)
		for k := range opts.Segments + 1 {
			name := fmt.Sprintf("%s.bbone.%02d", ed.NodeName(b), k)
			if names[name] {
				return nil, rep, fmt.Errorf("%w: node %q already exists; bone %q is split already", ErrBBoneInput, name, ed.NodeName(b))
			}
			names[name] = true
			r.names = append(r.names, name)
		}
		rigs = append(rigs, r)
	}

	// Append each bone's segment joints under it, resting on its rest-pose curve.
	restSegs := make([][]bbTRS, len(rigs))
	for ri, r := range rigs {
		lc := bbTRSIdentity()
		if r.child >= 0 {
			lc = bbTRSFrom(locals[r.child])
		}
		restSegs[ri] = r.segments(r.Curve(bbTRSFrom(locals[r.node]), lc, opts, false), opts, false)
		kids := ed.NodeChildren(r.node)
		for k, seg := range restSegs[ri] {
			j := ed.InternalAppendNode(r.names[k], seg.transform())
			r.joints = append(r.joints, j)
			kids = append(kids, j)
		}
		ed.SetNodeChildren(r.node, kids)
	}

	// Add the joints to every skin holding their bone, bound where they rest, and move the bone's weight onto them.
	reweighted := map[[3]int]bool{}
	for si := range ed.Skins {
		joints := ed.SkinJoints(si)
		mBind := ed.SkinBindBaseMatrix(si, worlds, doc)
		var ibms []math3d.Mat4
		if si < len(doc.Skins) && len(doc.Skins[si].InverseBindMatrices) == len(joints) {
			ibms = slices.Clone(doc.Skins[si].InverseBindMatrices)
		} else {
			ibms = make([]math3d.Mat4, len(joints))
			for k, j := range joints {
				inv, ok := worlds[j].Inverse()
				if !ok {
					return nil, rep, fmt.Errorf("bbone: joint %q matrix is not invertible", ed.NodeName(j))
				}
				ibms[k] = inv.Mul(mBind)
			}
		}
		oldSkinMats := make([]math3d.Mat4, len(joints))
		for k, j := range joints {
			oldSkinMats[k] = worlds[j].Mul(ibms[k])
		}
		type split struct {
			rig    int
			bone   int // skin joint index of the bone
			first  int // skin joint index of its head joint
			toBone math3d.Mat4
		}
		var splits []split
		for ri, r := range rigs {
			bi := slices.Index(joints, r.node)
			if bi < 0 {
				continue
			}
			if len(joints)+len(r.joints) > math.MaxUint16 {
				return nil, rep, fmt.Errorf("bbone: skin %d has too many joints", si)
			}
			toBone, ok := worlds[r.node].Inverse()
			if !ok {
				return nil, rep, fmt.Errorf("bbone: joint %q matrix is not invertible", ed.NodeName(r.node))
			}
			splits = append(splits, split{rig: ri, bone: bi, first: len(joints), toBone: toBone})
			for k, j := range r.joints {
				w := worlds[r.node].Mul(restSegs[ri][k].transform().ToMat4())
				inv, ok := w.Inverse()
				if !ok {
					return nil, rep, fmt.Errorf("bbone: segment joint %q matrix is not invertible", r.names[k])
				}
				joints = append(joints, j)
				ibms = append(ibms, inv.Mul(mBind))
			}
		}
		if len(splits) == 0 {
			continue
		}
		ed.SetSkinJoints(si, joints)
		if err := ed.WriteSkinIBMs(si, ibms); err != nil {
			return nil, rep, fmt.Errorf("bbone: %w", err)
		}

		meshIDs, err := bboneSkinMeshes(ed, si)
		if err != nil {
			return nil, rep, err
		}
		for _, mi := range meshIDs {
			var prims []map[string]json.RawMessage
			if err := json.Unmarshal(ed.Meshes[mi]["primitives"], &prims); err != nil {
				return nil, rep, fmt.Errorf("bbone: mesh %d primitives: %w", mi, err)
			}
			if len(prims) != len(doc.Meshes[mi].Primitives) {
				return nil, rep, fmt.Errorf("bbone: mesh %d primitives do not match the decoded mesh", mi)
			}
			changed := false
			for pi := range prims {
				var attrs map[string]int
				if err := json.Unmarshal(prims[pi]["attributes"], &attrs); err != nil {
					return nil, rep, fmt.Errorf("bbone: mesh %d primitive %d attributes: %w", mi, pi, err)
				}
				jAcc, hasJ := attrs["JOINTS_0"]
				wAcc, hasW := attrs["WEIGHTS_0"]
				if !hasJ || !hasW {
					continue
				}
				if _, more := attrs["JOINTS_1"]; more {
					return nil, rep, fmt.Errorf("bbone: mesh %d primitive %d has a second joint set; merge it with kiln meshskinfix first", mi, pi)
				}
				vj, compType, err := ed.ReadJointsAccessor(jAcc)
				if err != nil {
					return nil, rep, fmt.Errorf("bbone: %w", err)
				}
				vw, err := ed.ReadWeightsAccessor(wAcc)
				if err != nil {
					return nil, rep, fmt.Errorf("bbone: %w", err)
				}
				pos := doc.Meshes[mi].Primitives[pi].Positions
				if len(vj) != len(vw) || len(vj) != len(pos) {
					return nil, rep, fmt.Errorf("bbone: mesh %d primitive %d joint, weight and position counts differ", mi, pi)
				}
				primChanged := false
				for v := range vj {
					infl := scenecore6.UnpackInfluences(vj[v], vw[v])
					var rp math3d.Vec3
					for _, in := range infl {
						if int(in.Joint) < len(oldSkinMats) {
							rp = rp.Add(oldSkinMats[in.Joint].TransformPoint(pos[v]).Scale(float32(in.Weight)))
						}
					}
					entries := make([]scenecore3.JointWeight, 0, len(infl)+2)
					var touched []int
					for _, in := range infl {
						at := slices.IndexFunc(splits, func(s split) bool { return s.bone == int(in.Joint) })
						if at < 0 || in.Weight <= 0 {
							entries = append(entries, in)
							continue
						}
						sp := splits[at]
						r := rigs[sp.rig]
						y := r.frame.Conj().Rotate(bv3From(sp.toBone.TransformPoint(rp)))[1]
						seg, blend := segmentAt(y, r.length, opts.Segments)
						entries = append(entries,
							scenecore3.JointWeight{Joint: uint16(sp.first + seg), Weight: in.Weight * (1 - blend)},
							scenecore3.JointWeight{Joint: uint16(sp.first + seg + 1), Weight: in.Weight * blend})
						if !slices.Contains(touched, sp.rig) {
							touched = append(touched, sp.rig)
						}
					}
					if len(touched) == 0 {
						continue
					}
					merged := scenecore6.MergeJointWeights(entries)
					j4, w4, _ := scenecore7.PackInfluences(merged, 4, scenelod.FallbackJointFor(vj[v], len(joints)))
					change := 0.0
					if len(merged) > 4 {
						rep.VerticesCapped++
						change = bboneCapChange(merged, j4, w4)
					}
					for _, ri := range touched {
						rigs[ri].vertices++
						rigs[ri].maxChange = max(rigs[ri].maxChange, change)
					}
					rep.MaxWeightChange = max(rep.MaxWeightChange, change)
					if key := [3]int{mi, pi, v}; !reweighted[key] {
						reweighted[key] = true
						rep.VerticesReweighted++
					}
					vj[v], vw[v] = j4, w4
					primChanged = true
				}
				if primChanged {
					attrs["JOINTS_0"] = ed.WriteJointsAccessor(vj, compType == 5121)
					attrs["WEIGHTS_0"] = ed.WriteWeightsAccessor(vw)
					prims[pi]["attributes"], _ = json.Marshal(attrs)
					changed = true
				}
			}
			if changed {
				ed.Meshes[mi]["primitives"], _ = json.Marshal(prims)
			}
		}
	}

	// Bake the segment joints into every clip that moves a bone or its tail child.
	for ai := range doc.Animations {
		a := &doc.Animations[ai]
		retargeted := false
		for _, r := range rigs {
			var chans []*gltf.AnimationChannel
			var times []float64
			for ci := range a.Channels {
				ch := &a.Channels[ci]
				if (ch.TargetNode != r.node && (r.child < 0 || ch.TargetNode != r.child)) || (ch.Path != gltf.PathTranslation && ch.Path != gltf.PathRotation && ch.Path != gltf.PathScale) {
					continue
				}
				chans = append(chans, ch)
				for _, t := range ch.Times {
					times = append(times, float64(t))
				}
			}
			if len(chans) == 0 || len(times) == 0 {
				continue
			}
			times = bboneSampleTimes(times, opts.FPS)
			nt, nj := len(times), len(r.joints)
			tf := make([]float32, nt)
			trans := make([][]float32, nj)
			rots := make([][]float32, nj)
			scales := make([][]float32, nj)
			prevQ := make([]bq4, nj)
			for ti, t := range times {
				tf[ti] = float32(t)
				lb := bbTRSFrom(bboneSampleLocal(locals[r.node], r.node, chans, float32(t)))
				lc := bbTRSIdentity()
				if r.child >= 0 {
					lc = bbTRSFrom(bboneSampleLocal(locals[r.child], r.child, chans, float32(t)))
				}
				for k, seg := range r.segments(r.Curve(lb, lc, opts, true), opts, true) {
					q := seg.q
					if ti > 0 && q.Dot(prevQ[k]) < 0 {
						q = q.neg()
					}
					prevQ[k] = q
					trans[k] = append(trans[k], float32(seg.p[0]), float32(seg.p[1]), float32(seg.p[2]))
					rots[k] = append(rots[k], float32(q.x), float32(q.y), float32(q.z), float32(q.w))
					scales[k] = append(scales[k], float32(seg.s[0]), float32(seg.s[1]), float32(seg.s[2]))
				}
			}
			if err := ed.InternalAppendBBoneTracks(ai, r.joints, tf, trans, rots, scales); err != nil {
				return nil, rep, fmt.Errorf("bbone: %w", err)
			}
			name := a.Name
			if name == "" {
				name = fmt.Sprintf("#%d", ai)
			}
			r.clips = append(r.clips, name)
			rep.KeysWritten += nt * nj * 3
			retargeted = true
		}
		if retargeted {
			rep.ClipsRetargeted++
		}
	}

	out, err := ed.Pack()
	if err != nil {
		return nil, rep, fmt.Errorf("bbone: %w", err)
	}
	rep.Segments, rep.Handle = opts.Segments, opts.Handle
	for _, r := range rigs {
		br := BBoneBoneReport{
			Bone:            ed.NodeName(r.node),
			Length:          scenelod.PoseRound6(float64(worlds[r.node].TransformPoint(r.tail.toVec3()).Sub(worlds[r.node].TransformPoint(math3d.Vec3{})).Len())),
			Joints:          r.names,
			Vertices:        r.vertices,
			MaxWeightChange: scenelod.PoseRound6(r.maxChange),
			Clips:           r.clips,
		}
		if r.prevUsed {
			br.Prev = ed.NodeName(r.parent)
		}
		if r.nextUsed {
			br.Next = ed.NodeName(r.child)
		}
		rep.Bones = append(rep.Bones, br)
		rep.JointsAdded += len(r.joints)
	}
	rep.MaxWeightChange = scenelod.PoseRound6(rep.MaxWeightChange)
	rep.TotalBones = ed.CountSkinJoints()
	return out, rep, nil
}

// bboneCapChange returns the largest change of any one influence when merged, normalized, became the packed four.
func bboneCapChange(merged []scenecore3.JointWeight, j4 [4]uint16, w4 math3d.Vec4) float64 {
	sum := 0.0
	for _, e := range merged {
		sum += e.Weight
	}
	ws := [4]float64{float64(w4.X), float64(w4.Y), float64(w4.Z), float64(w4.W)}
	change := 0.0
	for _, e := range merged {
		after := 0.0
		for k := range 4 {
			if j4[k] == e.Joint && ws[k] > 0 {
				after += ws[k]
			}
		}
		change = max(change, math.Abs(after-e.Weight/bbNonZero(sum)))
	}
	return change
}

// bboneRig holds one split bone's rest geometry in its node's local space.
type bboneRig struct {
	node, parent, child int
	// prevUsed and nextUsed report whether the parent and child shape the handles under the chosen mode.
	prevUsed, nextUsed bool
	// prevSplit and nextSplit report whether the parent and child are split in the same run.
	prevSplit, nextSplit bool
	tail                 bv3
	length               float64
	frame                bq4 // bone frame (Y towards the tail) in node-local space
	parentTail           bv3
	parentFrame          bq4
	childTail            bv3
	childFrame           bq4
	names                []string
	joints               []int
	vertices             int
	maxChange            float64
	clips                []string
}

func newBBoneRig(ed *scenecore8.GlbEditor, b int, parents []int, locals []math3d.Transform, inSkin []bool, opts BBoneOptions) *bboneRig {
	r := &bboneRig{node: b, parent: -1, child: -1}
	r.tail, r.child = bboneTail(ed, b, locals, inSkin)
	r.length = r.tail.len()
	r.frame = bq4FromTo(bv3{0, 1, 0}, r.tail.norm())
	const connectEps = 1e-4
	if p := parents[b]; p >= 0 && inSkin[p] {
		r.parent = p
		r.parentTail, _ = bboneTail(ed, p, locals, inSkin)
		r.parentFrame = bq4FromTo(bv3{0, 1, 0}, r.parentTail.norm())
		connected := r.parentTail.Sub(bv3From(locals[b].Pos)).len() <= connectEps*max(1, r.parentTail.len())
		r.prevUsed = opts.Handle != BBoneHandleAuto || connected
	}
	if r.child >= 0 {
		r.childTail, _ = bboneTail(ed, r.child, locals, inSkin)
		r.childFrame = bq4FromTo(bv3{0, 1, 0}, r.childTail.norm())
		r.nextUsed = true
	}
	return r
}

// bboneTail returns node n's tail in its local space and the skin child it reaches: the skin child nearest the local +Y axis, the axis Blender's glTF exporter points bones along, or, for a leaf, the point scenecore2.LeafTail gives.
func bboneTail(ed *scenecore8.GlbEditor, n int, locals []math3d.Transform, inSkin []bool) (bv3, int) {
	best, bestCos := -1, -2.0
	for _, c := range ed.NodeChildren(n) {
		if c < 0 || c >= len(locals) || !inSkin[c] {
			continue
		}
		p := bv3From(locals[c].Pos)
		l := p.len()
		if l < 1e-6 {
			continue
		}
		if cos := p[1] / l; cos > bestCos+1e-9 {
			best, bestCos = c, cos
		}
	}
	if best >= 0 {
		return bv3From(locals[best].Pos), best
	}
	return bv3From(scenecore2.LeafTail(locals[n], ed.ParentMap()[n] < 0)), -1
}

// bboneTableSteps is how many equal parameter steps the arc length table of a segment curve has. Blender spaces its segment joints by such a table rather than by the exact arc length; with 32 steps kiln's joints land on Blender's to float precision.
const bboneTableSteps = 32

// bboneCurve is one B-Bone's Bezier curve in its bone frame (head at the origin, tail on +Y) with the twist each end takes from its handle bone.
type bboneCurve struct {
	ctl               [4]bv3
	rollHead, rollEnd float64
}

// bboneHandles are a handle bone's ends and orientation carried into the split bone's node space.
type bboneHandles struct {
	head, tail bv3
	frame      bq4
}

// Curve returns the bone's Bezier curve for the bone's local transform lb (under its parent) and its tail child's local transform lc (under the bone); posed applies the ease options, which, like a pose bone's Ease In and Ease Out, leave the rest shape alone.
//
// The curve runs from the head to the tail. Its handles leave the head along the parent and arrive at the tail along the child, as the Blender manual describes for the handle types: auto and absolute aim from the parent's head to this head and from this tail to the child's tail, and tangent along the handle bone's own axis. When the neighbour is split as well, auto and absolute instead aim across the pair (from the parent's head to this tail, or from this head to the child's tail), so the two curves meet smoothly. Both handles are as long as those of the circular arc turning through the angle between the two handle directions over the chord, (4/3)·tan(θ/4) of its radius, scaled by the ease options.
func (r *bboneRig) Curve(lb, lc bbTRS, opts BBoneOptions, posed bool) bboneCurve {
	toFrame := r.frame.Conj()
	tail := bv3{0, r.length, 0}
	c := bboneCurve{}
	dirHead, dirEnd := bv3{0, 1, 0}, bv3{0, 1, 0}
	if r.prevUsed {
		h := bboneHandles{head: lb.invPoint(bv3{}), tail: lb.invPoint(r.parentTail), frame: lb.q.Conj().Mul(r.parentFrame)}
		h.head, h.tail, h.frame = toFrame.Rotate(h.head), toFrame.Rotate(h.tail), toFrame.Mul(h.frame)
		raw := bv3{}.Sub(h.head)
		if opts.Handle == BBoneHandleTangent {
			raw = h.tail.Sub(h.head)
		}
		dirHead = raw
		if opts.Handle != BBoneHandleTangent && r.prevSplit {
			dirHead = tail.Sub(h.head)
		} else {
			// A split parent passes its twist on through its own tail, so this bone starts untwisted.
			c.rollHead = bboneRoll(h.frame, raw)
		}
	}
	if r.nextUsed {
		h := bboneHandles{head: lc.p, tail: lc.applyPoint(r.childTail), frame: lc.q.Mul(r.childFrame)}
		h.head, h.tail, h.frame = toFrame.Rotate(h.head), toFrame.Rotate(h.tail), toFrame.Mul(h.frame)
		raw := h.tail.Sub(tail)
		if opts.Handle == BBoneHandleTangent {
			raw = h.tail.Sub(h.head)
		}
		dirEnd = raw
		if opts.Handle != BBoneHandleTangent && r.nextSplit {
			dirEnd = h.tail
		}
		c.rollEnd = bboneRoll(h.frame, raw)
	}
	dirHead, dirEnd = dirHead.norm(), dirEnd.norm()
	easeIn, easeOut := 1.0, 1.0
	if posed {
		easeIn, easeOut = opts.EaseIn, opts.EaseOut
	}
	k := bboneCircleFactor(dirHead, dirEnd) * r.length
	c.ctl = [4]bv3{{}, dirHead.Scale(k * easeIn), tail.Sub(dirEnd.Scale(k * easeOut)), tail}
	return c
}

// bboneCircleFactor returns the handle length, as a share of the chord, of the cubic Bezier approximating a circular arc whose end tangents are the unit vectors a and b: (4/3)·tan(θ/4)·R for the arc of turning angle θ and radius R = chord / (2·sin(θ/2)), which simplifies to 2 / (3·(1 + cos(θ/2))). It is 1/3 for a straight line and 2/3 for a half turn.
func bboneCircleFactor(a, b bv3) float64 {
	cosHalf := min(1, a.Add(b).len()/2)
	return 2 / (3 * (1 + cosHalf))
}

// bboneRoll returns how far a handle bone with orientation frame is twisted about the direction dir its handle takes: the frame is first swung, by the shortest arc, so its Y axis lies along dir, and the angle is then that frame's turn about its Y axis relative to the shortest-arc frame from +Y to dir.
func bboneRoll(frame bq4, dir bv3) float64 {
	d := dir.norm()
	swung := bq4FromTo(frame.Rotate(bv3{0, 1, 0}), d).Mul(frame)
	tw := bq4FromTo(bv3{0, 1, 0}, d).Conj().Mul(swung)
	return 2 * math.Atan2(tw.y, tw.w)
}

// bboneEqualize returns the curve parameters of n+1 points spaced evenly by arc length from t=0 to t=1, the arc length being measured on bboneTableSteps equal parameter steps and read between them linearly.
func bboneEqualize(ctl [4]bv3, n int) []float64 {
	var lens [bboneTableSteps + 1]float64
	prev := ctl[0]
	for i := 1; i <= bboneTableSteps; i++ {
		p := bbBezier(ctl, float64(i)/bboneTableSteps)
		lens[i] = lens[i-1] + p.Sub(prev).len()
		prev = p
	}
	ts := make([]float64, n+1)
	ts[n] = 1
	total := lens[bboneTableSteps]
	if total <= 1e-12 {
		for k := range ts {
			ts[k] = float64(k) / float64(n)
		}
		return ts
	}
	i := 0
	for k := 1; k < n; k++ {
		want := total * float64(k) / float64(n)
		for i < bboneTableSteps-1 && lens[i+1] < want {
			i++
		}
		step := lens[i+1] - lens[i]
		f := 0.0
		if step > 1e-15 {
			f = (want - lens[i]) / step
		}
		ts[k] = (float64(i) + min(max(f, 0), 1)) / bboneTableSteps
	}
	return ts
}

// segments returns the local transforms under the bone's node of its n+1 segment joints along curve c. Each joint sits on the curve with its Y axis along the tangent, turned from the shortest-arc frame by a twist blended linearly from the head's to the tail's, plus, when posed, the roll options; posed also blends the thickness (X and Z scale) from ScaleIn to ScaleOut.
func (r *bboneRig) segments(c bboneCurve, opts BBoneOptions, posed bool) []bbTRS {
	n := opts.Segments
	ts := bboneEqualize(c.ctl, n)
	out := make([]bbTRS, n+1)
	for k, t := range ts {
		f := float64(k) / float64(n)
		tan := bbBezierD1(c.ctl, t)
		if tan.len() < 1e-9*max(r.length, 1e-9) {
			// A zero-length handle stalls the curve at its end; the second derivative still points along it.
			tan = bbBezierD2(c.ctl, t)
			if t > 0.5 {
				tan = tan.Scale(-1)
			}
		}
		if tan.len() < 1e-12 {
			tan = bv3{0, 1, 0}
		}
		roll := c.rollHead + (c.rollEnd-c.rollHead)*f
		thick := 1.0
		if posed {
			roll += (opts.RollIn + (opts.RollOut-opts.RollIn)*f) * math.Pi / 180
			thick = opts.ScaleIn + (opts.ScaleOut-opts.ScaleIn)*f
		}
		q := bq4FromTo(bv3{0, 1, 0}, tan.norm()).Mul(bq4AxisAngle(bv3{0, 1, 0}, roll))
		out[k] = bbTRS{p: r.frame.Rotate(bbBezier(c.ctl, t)), q: r.frame.Mul(q).Normalize(), s: bv3{thick, 1, thick}}
	}
	return out
}

// segmentAt maps a rest position y along a bone of the given length (bone frame, head at 0) to the segment it falls in and how far along that segment it is, clamped to the bone, as Blender's straight vertex mapping projects vertices onto the bone axis.
func segmentAt(y, length float64, n int) (int, float64) {
	u := 0.0
	if length > 1e-12 {
		u = min(max(y/length, 0), 1) * float64(n)
	}
	i := min(int(math.Floor(u)), n-1)
	return i, u - float64(i)
}

func bbBezier(c [4]bv3, t float64) bv3 {
	u := 1 - t
	return c[0].Scale(u * u * u).Add(c[1].Scale(3 * u * u * t)).Add(c[2].Scale(3 * u * t * t)).Add(c[3].Scale(t * t * t))
}

func bbBezierD1(c [4]bv3, t float64) bv3 {
	u := 1 - t
	return c[1].Sub(c[0]).Scale(3 * u * u).Add(c[2].Sub(c[1]).Scale(6 * u * t)).Add(c[3].Sub(c[2]).Scale(3 * t * t))
}

func bbBezierD2(c [4]bv3, t float64) bv3 {
	a := c[2].Sub(c[1].Scale(2)).Add(c[0])
	b := c[3].Sub(c[2].Scale(2)).Add(c[1])
	return a.Scale(6 * (1 - t)).Add(b.Scale(6 * t))
}

// bboneSampleTimes sorts and dedupes the source key times and adds a grid at fps between the first and last.
func bboneSampleTimes(times []float64, fps float64) []float64 {
	slices.Sort(times)
	lo, hi := times[0], times[len(times)-1]
	if fps > 0 && hi > lo {
		step := 1 / fps
		for t := lo + step; t < hi-step*1e-3; t += step {
			times = append(times, t)
		}
		slices.Sort(times)
	}
	out := times[:1]
	for _, t := range times[1:] {
		if t-out[len(out)-1] > 1e-6 {
			out = append(out, t)
		}
	}
	return out
}

// bboneSampleLocal returns node's local transform at time t with every channel of chans that targets it applied over its rest transform.
func bboneSampleLocal(rest math3d.Transform, node int, chans []*gltf.AnimationChannel, t float32) math3d.Transform {
	tr := rest
	for _, ch := range chans {
		if ch.TargetNode != node {
			continue
		}
		s := ch.Sample(t)
		switch ch.Path {
		case gltf.PathTranslation:
			tr.Pos = s.Translation
		case gltf.PathRotation:
			tr.Rot = s.Rotation
		case gltf.PathScale:
			tr.Scale = s.Scale
		}
	}
	return tr
}

// bboneSkinMeshes lists the meshes drawn with skin si, rejecting a mesh another skin also deforms, since its joint indices could mean either.
func bboneSkinMeshes(ed *scenecore8.GlbEditor, si int) ([]int, error) {
	skinOf := map[int]int{}
	var out []int
	for _, n := range ed.Nodes {
		skRaw, hasSkin := n["skin"]
		mRaw, hasMesh := n["mesh"]
		if !hasSkin || !hasMesh {
			continue
		}
		var sk, mi int
		if json.Unmarshal(skRaw, &sk) != nil || json.Unmarshal(mRaw, &mi) != nil || mi < 0 || mi >= len(ed.Meshes) {
			continue
		}
		if prev, seen := skinOf[mi]; seen && prev != sk && (prev == si || sk == si) {
			return nil, fmt.Errorf("bbone: mesh %d is deformed by skins %d and %d", mi, prev, sk)
		}
		skinOf[mi] = sk
		if sk == si && !slices.Contains(out, mi) {
			out = append(out, mi)
		}
	}
	slices.Sort(out)
	return out, nil
}

// --- double-precision helpers ---

type bv3 [3]float64

func bv3From(v math3d.Vec3) bv3 { return bv3{float64(v.X), float64(v.Y), float64(v.Z)} }

func (a bv3) Add(b bv3) bv3 { return bv3{a[0] + b[0], a[1] + b[1], a[2] + b[2]} }

func (a bv3) Sub(b bv3) bv3 { return bv3{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }

func (a bv3) Scale(s float64) bv3 { return bv3{a[0] * s, a[1] * s, a[2] * s} }

func (a bv3) Dot(b bv3) float64 { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }

func (a bv3) len() float64 { return math.Sqrt(a.Dot(a)) }

func (a bv3) mulEach(b bv3) bv3 { return bv3{a[0] * b[0], a[1] * b[1], a[2] * b[2]} }

func (a bv3) toVec3() math3d.Vec3 {
	return math3d.Vec3{X: float32(a[0]), Y: float32(a[1]), Z: float32(a[2])}
}

func (a bv3) cross(b bv3) bv3 {
	return bv3{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}

func (a bv3) divEach(b bv3) bv3 {
	return bv3{a[0] / bbNonZero(b[0]), a[1] / bbNonZero(b[1]), a[2] / bbNonZero(b[2])}
}

func (a bv3) norm() bv3 { return a.Scale(1 / bbNonZero(a.len())) }

func bq4From(q math3d.Quat) bq4 {
	return bq4{float64(q.X), float64(q.Y), float64(q.Z), float64(q.W)}.Normalize()
}

func (q bq4) Dot(b bq4) float64 { return q.x*b.x + q.y*b.y + q.z*b.z + q.w*b.w }

func (q bq4) neg() bq4 { return bq4{-q.x, -q.y, -q.z, -q.w} }

func (q bq4) Conj() bq4 { return bq4{-q.x, -q.y, -q.z, q.w} }

func (q bq4) toQuat() math3d.Quat {
	return math3d.Quat{X: float32(q.x), Y: float32(q.y), Z: float32(q.z), W: float32(q.w)}
}

func bq4AxisAngle(axis bv3, a float64) bq4 {
	s := math.Sin(a / 2)
	n := axis.norm()
	return bq4{n[0] * s, n[1] * s, n[2] * s, math.Cos(a / 2)}
}

type bq4 struct{ x, y, z, w float64 }

// bbNonZero keeps a divisor away from zero so a degenerate scale or length stays finite.
func bbNonZero(b float64) float64 {
	if math.Abs(b) < 1e-12 {
		return math.Copysign(1e-12, b)
	}
	return b
}

func (q bq4) Normalize() bq4 {
	l := math.Sqrt(q.Dot(q))
	if l < 1e-15 {
		return bq4{w: 1}
	}
	return bq4{q.x / l, q.y / l, q.z / l, q.w / l}
}

func (q bq4) Mul(b bq4) bq4 {
	return bq4{
		q.w*b.x + q.x*b.w + q.y*b.z - q.z*b.y,
		q.w*b.y - q.x*b.z + q.y*b.w + q.z*b.x,
		q.w*b.z + q.x*b.y - q.y*b.x + q.z*b.w,
		q.w*b.w - q.x*b.x - q.y*b.y - q.z*b.z,
	}
}

func (q bq4) Rotate(v bv3) bv3 {
	u := bv3{q.x, q.y, q.z}
	t := u.cross(v).Scale(2)
	return v.Add(t.Scale(q.w)).Add(u.cross(t))
}

// bq4FromTo returns the shortest-arc rotation turning unit vector a onto unit vector b; opposite vectors turn half a revolution about an axis at right angles to a.
func bq4FromTo(a, b bv3) bq4 {
	c := 1 + a.Dot(b)
	if c < 1e-12 {
		// Any axis across a works; take the one through the world axis a leans on least.
		k := 0
		for i := 1; i < 3; i++ {
			if math.Abs(a[i]) < math.Abs(a[k]) {
				k = i
			}
		}
		var e bv3
		e[k] = 1
		ax := a.cross(e).norm()
		return bq4{ax[0], ax[1], ax[2], 0}
	}
	x := a.cross(b)
	return bq4{x[0], x[1], x[2], c}.Normalize()
}

// bbTRS is a node-local translation, rotation and scale in double precision.
type bbTRS struct {
	p bv3
	q bq4
	s bv3
}

func bbTRSIdentity() bbTRS { return bbTRS{q: bq4{w: 1}, s: bv3{1, 1, 1}} }

func bbTRSFrom(t math3d.Transform) bbTRS {
	return bbTRS{p: bv3From(t.Pos), q: bq4From(t.Rot), s: bv3From(t.Scale)}
}

func (t bbTRS) applyPoint(x bv3) bv3 { return t.p.Add(t.q.Rotate(t.s.mulEach(x))) }

func (t bbTRS) invPoint(x bv3) bv3 { return t.q.Conj().Rotate(x.Sub(t.p)).divEach(t.s) }

func (t bbTRS) transform() math3d.Transform {
	return math3d.Transform{Pos: t.p.toVec3(), Rot: t.q.toQuat(), Scale: t.s.toVec3()}
}
