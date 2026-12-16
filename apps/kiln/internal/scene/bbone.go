package scene

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"path"
	"slices"
	"sort"
	"strings"

	"github.com/nsgo-dev/game/pkg/gltf"
	"github.com/nsgo-dev/game/pkg/math3d"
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
		return fmt.Errorf("%w: -bones needs at least one bone name or pattern", ErrBBoneInput)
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

// SplitBBones converts the skin joints matching opts.Bones into Blender-style bendy bones made of real joints, so an engine without B-Bone support deforms the mesh the way Blender does. Each bone gets Segments+1 child joints on the cubic Bezier Blender builds from the bone and its handle neighbours (BKE_pchan_bbone_spline_setup), spaced evenly by arc length; each vertex's weight on the bone is shared between the two joints around its projection on the rest bone, as Blender blends neighbouring segment matrices, then capped at four influences and renormalized. Every clip that moves the bone or its tail child gets segment joint tracks evaluated from the curve at its keys and at opts.FPS, and the rest pose skins exactly as before.
func SplitBBones(glb []byte, opts BBoneOptions) ([]byte, BBoneReport, error) {
	var rep BBoneReport
	if err := NormalizeBBoneOptions(&opts); err != nil {
		return nil, rep, err
	}
	doc, err := gltf.Load(glb, nil)
	if err != nil {
		return nil, rep, fmt.Errorf("bbone: %w", err)
	}
	if len(doc.Skins) == 0 {
		return nil, rep, errors.New("bbone: model has no skins")
	}
	ed, err := newGLBEditor(glb)
	if err != nil {
		return nil, rep, fmt.Errorf("bbone: %w", err)
	}
	if len(doc.Nodes) != len(ed.nodes) || len(doc.Animations) != len(ed.animations) || len(doc.Meshes) != len(ed.meshes) {
		return nil, rep, errors.New("bbone: decoded document does not match the file's nodes, meshes or animations")
	}

	inSkin := ed.skinJointMask()
	var selected []int
	for _, p := range opts.Bones {
		hit := false
		for i := range ed.nodes {
			if !inSkin[i] {
				continue
			}
			if ok, _ := path.Match(p, ed.nodeName(i)); ok {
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
	for i := range ed.nodes {
		names[ed.nodeName(i)] = true
	}
	parents := ed.parentMap()
	locals := ed.localTransforms()
	worlds := ed.worldMatrices()

	rigs := make([]*bboneRig, 0, len(selected))
	for _, b := range selected {
		r := newBBoneRig(ed, b, parents, locals, inSkin, opts)
		for k := 0; k <= opts.Segments; k++ {
			n := fmt.Sprintf("%s.bbone.%02d", ed.nodeName(b), k)
			if names[n] {
				return nil, rep, fmt.Errorf("%w: node %q already exists; bone %q looks split already", ErrBBoneInput, n, ed.nodeName(b))
			}
			names[n] = true
			r.names = append(r.names, n)
		}
		rigs = append(rigs, r)
	}

	// Append segment nodes under each bone, posed with the pose offsets; bind them at the plain rest curve.
	restWorldSeg := make([][]math3d.Mat4, len(rigs))
	for ri, r := range rigs {
		lb := bbTRSFrom(locals[r.node])
		lc := bbTRSIdentity()
		if r.child >= 0 {
			lc = bbTRSFrom(locals[r.child])
		}
		posed := r.curve(lb, lc, opts, true)
		rest := r.curve(lb, lc, opts, false)
		kids := ed.nodeChildren(r.node)
		for k := range posed {
			idx := ed.appendNode(r.names[k], posed[k].transform())
			r.joints = append(r.joints, idx)
			kids = append(kids, idx)
			restWorldSeg[ri] = append(restWorldSeg[ri], worlds[r.node].Mul(rest[k].transform().ToMat4()))
		}
		ed.setNodeChildren(r.node, kids)
	}

	// Append segment joints and their inverse bind matrices to every skin holding a split bone.
	type skinSplit struct {
		rig      int
		segments []uint16
	}
	splitsBySkin := make([]map[uint16]skinSplit, len(ed.skins))
	for si := range ed.skins {
		joints := ed.skinJoints(si)
		var hits []int
		for ri, r := range rigs {
			if slices.Contains(joints, r.node) {
				hits = append(hits, ri)
			}
		}
		if len(hits) == 0 {
			continue
		}
		mBind := ed.skinBindBaseMatrix(si, worlds, doc)
		var ibms []math3d.Mat4
		if si < len(doc.Skins) && len(doc.Skins[si].InverseBindMatrices) == len(joints) {
			ibms = slices.Clone(doc.Skins[si].InverseBindMatrices)
		} else {
			ibms = make([]math3d.Mat4, len(joints))
			for k, j := range joints {
				inv, ok := worlds[j].Inverse()
				if !ok {
					return nil, rep, fmt.Errorf("bbone: joint %q matrix is not invertible", ed.nodeName(j))
				}
				ibms[k] = inv.Mul(mBind)
			}
		}
		oldSkinMats := make([]math3d.Mat4, len(joints))
		for k, j := range joints {
			oldSkinMats[k] = worlds[j].Mul(ibms[k])
		}
		splits := map[uint16]skinSplit{}
		for _, ri := range hits {
			r := rigs[ri]
			sp := skinSplit{rig: ri}
			for k, node := range r.joints {
				inv, ok := restWorldSeg[ri][k].Inverse()
				if !ok {
					return nil, rep, fmt.Errorf("bbone: segment joint %q matrix is not invertible", r.names[k])
				}
				if len(joints) >= math.MaxUint16 {
					return nil, rep, fmt.Errorf("bbone: skin %d has too many joints", si)
				}
				sp.segments = append(sp.segments, uint16(len(joints)))
				joints = append(joints, node)
				ibms = append(ibms, inv.Mul(mBind))
			}
			splits[uint16(slices.Index(joints, r.node))] = sp
		}
		ed.setSkinJoints(si, joints)
		if err := ed.writeSkinIBMs(si, ibms); err != nil {
			return nil, rep, fmt.Errorf("bbone: %w", err)
		}
		splitsBySkin[si] = splits

		// Reweight every primitive of the meshes this skin deforms.
		meshIDs, err := bboneSkinMeshes(ed, si)
		if err != nil {
			return nil, rep, err
		}
		for _, mi := range meshIDs {
			var prims []map[string]json.RawMessage
			if err := json.Unmarshal(ed.meshes[mi]["primitives"], &prims); err != nil {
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
					return nil, rep, fmt.Errorf("bbone: mesh %d primitive %d has a second joint set; merge it with kiln skinprune first", mi, pi)
				}
				vj, compType, err := ed.readJointsAccessor(jAcc)
				if err != nil {
					return nil, rep, fmt.Errorf("bbone: %w", err)
				}
				vw, err := ed.readWeightsAccessor(wAcc)
				if err != nil {
					return nil, rep, fmt.Errorf("bbone: %w", err)
				}
				pos := doc.Meshes[mi].Primitives[pi].Positions
				if len(vj) != len(vw) || len(vj) != len(pos) {
					return nil, rep, fmt.Errorf("bbone: mesh %d primitive %d joint, weight and position counts differ", mi, pi)
				}
				primChanged := false
				for v := range vj {
					infl := unpackInfluences(vj[v], vw[v])
					touched := -1
					for _, in := range infl {
						if _, ok := splits[in.joint]; ok {
							touched = splits[in.joint].rig
							break
						}
					}
					if touched < 0 {
						continue
					}
					// The rest skinned position decides where along each split bone the vertex lies.
					var rp math3d.Vec3
					for _, in := range infl {
						if int(in.joint) < len(oldSkinMats) {
							rp = rp.Add(oldSkinMats[in.joint].TransformPoint(pos[v]).Scale(float32(in.weight)))
						}
					}
					var entries []jointWeight
					for _, in := range infl {
						sp, ok := splits[in.joint]
						if !ok {
							entries = append(entries, in)
							continue
						}
						i, f := rigs[sp.rig].segmentAt(worlds, rp, opts.Segments)
						entries = append(entries, jointWeight{joint: sp.segments[i], weight: in.weight * (1 - f)})
						if f > 0 {
							entries = append(entries, jointWeight{joint: sp.segments[i+1], weight: in.weight * f})
						}
						rigs[sp.rig].vertices++
					}
					merged := mergeJointWeights(entries)
					var sum float64
					for _, e := range merged {
						sum += e.weight
					}
					j4, w4, _ := packInfluences(merged, 4, fallbackJointFor(vj[v], len(joints)))
					final := map[uint16]float64{}
					for s, w := range [4]float32{w4.X, w4.Y, w4.Z, w4.W} {
						if w > 0 {
							final[j4[s]] += float64(w)
						}
					}
					var change float64
					for _, e := range merged {
						change = max(change, math.Abs(final[e.joint]-e.weight/sum))
					}
					if len(merged) > 4 {
						rep.VerticesCapped++
					}
					r := rigs[touched]
					r.maxChange = max(r.maxChange, change)
					rep.MaxWeightChange = max(rep.MaxWeightChange, change)
					rep.VerticesReweighted++
					vj[v], vw[v] = j4, w4
					primChanged = true
				}
				if primChanged {
					attrs["JOINTS_0"] = ed.writeJointsAccessor(vj, compType == 5121)
					attrs["WEIGHTS_0"] = ed.writeWeightsAccessor(vw)
					prims[pi]["attributes"], _ = json.Marshal(attrs)
					changed = true
				}
			}
			if changed {
				ed.meshes[mi]["primitives"], _ = json.Marshal(prims)
			}
		}
	}

	// Retarget clips: sample the curve wherever the bone or its tail child moves.
	for ai := range doc.Animations {
		a := &doc.Animations[ai]
		retargeted := false
		for _, r := range rigs {
			var chans []*gltf.AnimationChannel
			var times []float64
			for ci := range a.Channels {
				ch := &a.Channels[ci]
				if ch.TargetNode != r.node && (r.child < 0 || ch.TargetNode != r.child) {
					continue
				}
				if ch.Path != gltf.PathTranslation && ch.Path != gltf.PathRotation && ch.Path != gltf.PathScale {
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
			n := len(times)
			trans := make([][]float32, len(r.joints))
			rots := make([][]float32, len(r.joints))
			scales := make([][]float32, len(r.joints))
			prevQ := make([]bq4, len(r.joints))
			for ti, t := range times {
				lb := bbTRSFrom(bboneSampleLocal(locals[r.node], r.node, chans, float32(t)))
				lc := bbTRSIdentity()
				if r.child >= 0 {
					lc = bbTRSFrom(bboneSampleLocal(locals[r.child], r.child, chans, float32(t)))
				}
				for k, seg := range r.curve(lb, lc, opts, true) {
					q := seg.q
					if ti > 0 && q.dot(prevQ[k]) < 0 {
						q = q.neg()
					}
					prevQ[k] = q
					trans[k] = append(trans[k], float32(seg.p[0]), float32(seg.p[1]), float32(seg.p[2]))
					rots[k] = append(rots[k], float32(q.x), float32(q.y), float32(q.z), float32(q.w))
					scales[k] = append(scales[k], float32(seg.s[0]), float32(seg.s[1]), float32(seg.s[2]))
				}
			}
			tf := make([]float32, n)
			for i, t := range times {
				tf[i] = float32(t)
			}
			if err := ed.appendBBoneTracks(ai, r.joints, tf, trans, rots, scales); err != nil {
				return nil, rep, fmt.Errorf("bbone: %w", err)
			}
			name := a.Name
			if name == "" {
				name = fmt.Sprintf("#%d", ai)
			}
			r.clips = append(r.clips, name)
			rep.KeysWritten += n * len(r.joints) * 3
			retargeted = true
		}
		if retargeted {
			rep.ClipsRetargeted++
		}
	}

	out, err := ed.pack()
	if err != nil {
		return nil, rep, fmt.Errorf("bbone: %w", err)
	}
	rep.Segments = opts.Segments
	rep.Handle = opts.Handle
	for _, r := range rigs {
		br := BBoneBoneReport{
			Bone:            ed.nodeName(r.node),
			Length:          poseRound6(r.length),
			Joints:          r.names,
			Vertices:        r.vertices,
			MaxWeightChange: poseRound6(r.maxChange),
			Clips:           r.clips,
		}
		if r.prevUsed {
			br.Prev = ed.nodeName(r.parent)
		}
		if r.nextUsed {
			br.Next = ed.nodeName(r.child)
		}
		rep.Bones = append(rep.Bones, br)
		rep.JointsAdded += len(r.joints)
	}
	rep.MaxWeightChange = poseRound6(rep.MaxWeightChange)
	rep.TotalBones = ed.countSkinJoints()
	return out, rep, nil
}

// bboneRig holds one split bone's rest geometry in its node's local space.
type bboneRig struct {
	node, parent, child int
	// prevUsed and nextUsed report whether the parent and child shape the handles under the chosen mode.
	prevUsed, nextUsed bool
	tail               bv3
	length             float64
	frame              bq4 // bone frame (Y towards the tail) in node-local space
	parentTail         bv3
	parentFrame        bq4
	childTail          bv3
	childFrame         bq4
	names              []string
	joints             []int
	vertices           int
	maxChange          float64
	clips              []string
}

func newBBoneRig(ed *glbEditor, b int, parents []int, locals []math3d.Transform, inSkin []bool, opts BBoneOptions) *bboneRig {
	r := &bboneRig{node: b, parent: -1, child: -1}
	r.tail, r.child = bboneTail(ed, b, locals, inSkin)
	r.length = r.tail.len()
	r.frame = bq4FromTo(bv3{0, 1, 0}, r.tail.norm())
	const connectEps = 1e-4
	if p := parents[b]; p >= 0 && inSkin[p] {
		r.parent = p
		r.parentTail, _ = bboneTail(ed, p, locals, inSkin)
		r.parentFrame = bq4FromTo(bv3{0, 1, 0}, r.parentTail.norm())
		connected := r.parentTail.sub(bv3From(locals[b].Pos)).len() <= connectEps*max(1, r.parentTail.len())
		r.prevUsed = opts.Handle != BBoneHandleAuto || connected
	}
	if r.child >= 0 {
		r.childTail, _ = bboneTail(ed, r.child, locals, inSkin)
		r.childFrame = bq4FromTo(bv3{0, 1, 0}, r.childTail.norm())
		r.nextUsed = true
	}
	return r
}

// bboneTail returns node n's tail in its local space and the skin child it reaches: the skin child nearest the local +Y axis, the axis Blender's glTF exporter points bones along, or, for a leaf, a point on +Y as far as the node is from its parent.
func bboneTail(ed *glbEditor, n int, locals []math3d.Transform, inSkin []bool) (bv3, int) {
	best, bestCos := -1, -2.0
	for _, c := range ed.nodeChildren(n) {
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
	l := bv3From(locals[n].Pos).len()
	if l < 1e-6 {
		l = 0.1
	}
	return bv3{0, l, 0}, -1
}

// segmentAt maps a rest-space point to the segment joint pair around its projection on the rest bone and the blend towards the second, as Blender's BKE_pchan_bbone_deform_segment_index does.
func (r *bboneRig) segmentAt(worlds []math3d.Mat4, p math3d.Vec3, segments int) (int, float64) {
	inv, ok := worlds[r.node].Inverse()
	if !ok || r.length <= 0 {
		return 0, 0
	}
	local := bv3From(inv.TransformPoint(p))
	y := r.frame.conj().rotate(local)[1]
	pre := math.Min(math.Max(y/r.length*float64(segments), 0), float64(segments))
	i := min(int(math.Floor(pre)), segments-1)
	return i, pre - float64(i)
}

// curve evaluates the B-Bone for the bone's and its tail child's local transforms and returns the Segments+1 segment transforms in the bone node's local space; withOffsets adds the roll and scale in/out.
func (r *bboneRig) curve(lb, lc bbTRS, opts BBoneOptions, withOffsets bool) []bbTRS {
	toBone := r.frame.conj()
	L := r.length
	tail := bv3{0, L, 0}
	h1, h2 := bv3{0, 1, 0}, bv3{0, 1, 0}
	var roll1, roll2 float64
	if r.prevUsed {
		head := toBone.rotate(lb.invPoint(bv3{}))
		var d bv3
		if opts.Handle == BBoneHandleTangent {
			d = toBone.rotate(lb.invPoint(r.parentTail)).sub(head)
		} else {
			d = head.scale(-1)
		}
		if d.len() > 1e-9 {
			h1 = d.norm()
		}
		roll1 = bboneRoll(toBone.mul(lb.q.conj()).mul(r.parentFrame), h1)
	}
	if r.nextUsed {
		head := toBone.rotate(lc.p)
		far := toBone.rotate(lc.applyPoint(r.childTail))
		var d bv3
		if opts.Handle == BBoneHandleTangent {
			d = far.sub(head)
		} else {
			d = far.sub(tail)
		}
		if d.len() > 1e-9 {
			h2 = d.norm()
		}
		roll2 = bboneRoll(toBone.mul(lc.q).mul(r.childFrame), h2)
	}
	sIn, sOut := 1.0, 1.0
	if withOffsets {
		roll1 += opts.RollIn * math.Pi / 180
		roll2 += opts.RollOut * math.Pi / 180
		sIn, sOut = opts.ScaleIn, opts.ScaleOut
	}
	f := L * bboneCircleFactor(h1, h2) / 0.75
	ctl := [4]bv3{{}, h1.scale(opts.EaseIn * f), tail.sub(h2.scale(opts.EaseOut * f)), tail}
	ts := bboneEqualize(ctl, opts.Segments)
	out := make([]bbTRS, len(ts))
	for k, t := range ts {
		axis := bbBezierD1(ctl, t)
		const gap = 1e-3
		if k == 0 || k == len(ts)-1 {
			d2 := bbBezierD2(ctl, t)
			if k == len(ts)-1 {
				d2 = d2.scale(-1)
			}
			if axis.dot(axis) < d2.dot(d2)*gap*gap {
				axis = axis.add(d2.scale(gap))
			}
		}
		if axis.len() < 1e-12 {
			axis = bv3{0, 1, 0}
		}
		fac := float64(k) / float64(opts.Segments)
		roll := roll1 + (roll2-roll1)*fac
		sc := sIn + (sOut-sIn)*fac
		rot := bq4FromTo(bv3{0, 1, 0}, axis.norm()).mul(bq4AxisAngle(bv3{0, 1, 0}, roll))
		out[k] = bbTRS{p: r.frame.rotate(bbBezier(ctl, t)), q: r.frame.mul(rot).normalize(), s: bv3{sc, 1, sc}}
	}
	return out
}

// bboneRoll is Blender's mat3_vec_to_roll: the twist about vec of rotation q relative to the untwisted frame aimed along vec.
func bboneRoll(q bq4, vec bv3) float64 {
	rel := bq4FromTo(bv3{0, 1, 0}, vec).conj().mul(q)
	z := rel.rotate(bv3{0, 0, 1})
	return math.Atan2(z[0], z[2])
}

// bboneCircleFactor is Blender's cubic_tangent_factor_circle_v3 for unit tangents.
func bboneCircleFactor(a, b bv3) float64 {
	const eps = 1e-7
	d := a.dot(b)
	if d > 1-eps {
		return 0.25
	}
	if d < -1+eps {
		return 0.5
	}
	ang := math.Acos(d) / 2
	s, c := math.Sin(ang), math.Cos(ang)
	return ((1 - c) / (s * 2)) / s
}

// bboneEqualize returns the curve parameters of segments+1 points evenly spaced by arc length.
func bboneEqualize(ctl [4]bv3, segments int) []float64 {
	const samples = 1024
	cum := make([]float64, samples+1)
	prev := ctl[0]
	for i := 1; i <= samples; i++ {
		p := bbBezier(ctl, float64(i)/samples)
		cum[i] = cum[i-1] + p.sub(prev).len()
		prev = p
	}
	ts := make([]float64, segments+1)
	ts[segments] = 1
	total := cum[samples]
	if total <= 0 {
		for k := range ts {
			ts[k] = float64(k) / float64(segments)
		}
		return ts
	}
	for k := 1; k < segments; k++ {
		target := total * float64(k) / float64(segments)
		i := sort.SearchFloat64s(cum, target)
		i = min(max(i, 1), samples)
		span := cum[i] - cum[i-1]
		frac := 0.0
		if span > 0 {
			frac = (target - cum[i-1]) / span
		}
		ts[k] = (float64(i-1) + frac) / samples
	}
	return ts
}

func bbBezier(c [4]bv3, t float64) bv3 {
	u := 1 - t
	return c[0].scale(u * u * u).add(c[1].scale(3 * u * u * t)).add(c[2].scale(3 * u * t * t)).add(c[3].scale(t * t * t))
}

func bbBezierD1(c [4]bv3, t float64) bv3 {
	u := 1 - t
	return c[1].sub(c[0]).scale(3 * u * u).add(c[2].sub(c[1]).scale(6 * u * t)).add(c[3].sub(c[2]).scale(3 * t * t))
}

func bbBezierD2(c [4]bv3, t float64) bv3 {
	a := c[2].sub(c[1].scale(2)).add(c[0])
	b := c[3].sub(c[2].scale(2)).add(c[1])
	return a.scale(6 * (1 - t)).add(b.scale(6 * t))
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
func bboneSkinMeshes(ed *glbEditor, si int) ([]int, error) {
	skinOf := map[int]int{}
	var out []int
	for _, n := range ed.nodes {
		skRaw, hasSkin := n["skin"]
		mRaw, hasMesh := n["mesh"]
		if !hasSkin || !hasMesh {
			continue
		}
		var sk, mi int
		if json.Unmarshal(skRaw, &sk) != nil || json.Unmarshal(mRaw, &mi) != nil || mi < 0 || mi >= len(ed.meshes) {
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

// appendBBoneTracks adds LINEAR translation, rotation and scale tracks for nodes to animation ai, sharing one time accessor.
func (e *glbEditor) appendBBoneTracks(ai int, nodes []int, times []float32, trans, rots, scales [][]float32) error {
	anim := e.animations[ai]
	var samplers, channels []json.RawMessage
	if raw, ok := anim["samplers"]; ok {
		if err := json.Unmarshal(raw, &samplers); err != nil {
			return fmt.Errorf("animation %d samplers: %w", ai, err)
		}
	}
	if raw, ok := anim["channels"]; ok {
		if err := json.Unmarshal(raw, &channels); err != nil {
			return fmt.Errorf("animation %d channels: %w", ai, err)
		}
	}
	floats := func(vals []float32) []byte {
		raw := make([]byte, 0, 4*len(vals))
		for _, v := range vals {
			raw = binary.LittleEndian.AppendUint32(raw, math.Float32bits(v))
		}
		return raw
	}
	input := e.appendAccessorBytes(floats(times), 5126, "SCALAR", len(times))
	e.accessors[input]["min"], _ = json.Marshal([]float32{times[0]})
	e.accessors[input]["max"], _ = json.Marshal([]float32{times[len(times)-1]})
	for k, node := range nodes {
		for _, tr := range []struct {
			path string
			typ  string
			vals []float32
		}{{"translation", "VEC3", trans[k]}, {"rotation", "VEC4", rots[k]}, {"scale", "VEC3", scales[k]}} {
			out := e.appendAccessorBytes(floats(tr.vals), 5126, tr.typ, len(times))
			s, _ := json.Marshal(map[string]any{"input": input, "output": out, "interpolation": "LINEAR"})
			samplers = append(samplers, s)
			c, _ := json.Marshal(map[string]any{"sampler": len(samplers) - 1, "target": map[string]any{"node": node, "path": tr.path}})
			channels = append(channels, c)
		}
	}
	anim["samplers"], _ = json.Marshal(samplers)
	anim["channels"], _ = json.Marshal(channels)
	return nil
}

// --- double-precision helpers ---

type bv3 [3]float64

func bv3From(v math3d.Vec3) bv3   { return bv3{float64(v.X), float64(v.Y), float64(v.Z)} }
func (a bv3) add(b bv3) bv3       { return bv3{a[0] + b[0], a[1] + b[1], a[2] + b[2]} }
func (a bv3) sub(b bv3) bv3       { return bv3{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }
func (a bv3) scale(s float64) bv3 { return bv3{a[0] * s, a[1] * s, a[2] * s} }
func (a bv3) dot(b bv3) float64   { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }
func (a bv3) len() float64        { return math.Sqrt(a.dot(a)) }
func (a bv3) mulEach(b bv3) bv3   { return bv3{a[0] * b[0], a[1] * b[1], a[2] * b[2]} }
func (a bv3) toVec3() math3d.Vec3 {
	return math3d.Vec3{X: float32(a[0]), Y: float32(a[1]), Z: float32(a[2])}
}
func (a bv3) cross(b bv3) bv3 {
	return bv3{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}
func (a bv3) divEach(b bv3) bv3 {
	return bv3{a[0] / bbNonZero(b[0]), a[1] / bbNonZero(b[1]), a[2] / bbNonZero(b[2])}
}
func (a bv3) norm() bv3 { return a.scale(1 / bbNonZero(a.len())) }
func bq4From(q math3d.Quat) bq4 {
	return bq4{float64(q.X), float64(q.Y), float64(q.Z), float64(q.W)}.normalize()
}
func (q bq4) dot(b bq4) float64 { return q.x*b.x + q.y*b.y + q.z*b.z + q.w*b.w }
func (q bq4) neg() bq4          { return bq4{-q.x, -q.y, -q.z, -q.w} }
func (q bq4) conj() bq4         { return bq4{-q.x, -q.y, -q.z, q.w} }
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

func (q bq4) normalize() bq4 {
	l := math.Sqrt(q.dot(q))
	if l < 1e-15 {
		return bq4{w: 1}
	}
	return bq4{q.x / l, q.y / l, q.z / l, q.w / l}
}

func (q bq4) mul(b bq4) bq4 {
	return bq4{
		q.w*b.x + q.x*b.w + q.y*b.z - q.z*b.y,
		q.w*b.y - q.x*b.z + q.y*b.w + q.z*b.x,
		q.w*b.z + q.x*b.y - q.y*b.x + q.z*b.w,
		q.w*b.w - q.x*b.x - q.y*b.y - q.z*b.z,
	}
}

func (q bq4) rotate(v bv3) bv3 {
	u := bv3{q.x, q.y, q.z}
	t := u.cross(v).scale(2)
	return v.add(t.scale(q.w)).add(u.cross(t))
}

// bq4FromTo is the shortest rotation taking unit a onto unit b, turning about Z when they are opposite, as Blender's vec_roll_to_mat3 does for -Y.
func bq4FromTo(a, b bv3) bq4 {
	d := a.dot(b)
	if d < -1+1e-12 {
		return bq4AxisAngle(bv3{0, 0, 1}, math.Pi)
	}
	c := a.cross(b)
	return bq4{c[0], c[1], c[2], 1 + d}.normalize()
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

func (t bbTRS) applyPoint(x bv3) bv3 { return t.p.add(t.q.rotate(t.s.mulEach(x))) }
func (t bbTRS) invPoint(x bv3) bv3   { return t.q.conj().rotate(x.sub(t.p)).divEach(t.s) }

func (t bbTRS) transform() math3d.Transform {
	return math3d.Transform{Pos: t.p.toVec3(), Rot: t.q.toQuat(), Scale: t.s.toVec3()}
}
