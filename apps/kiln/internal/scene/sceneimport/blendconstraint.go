package sceneimport

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendconstraint"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/polymesh"
)

// bakesInfluence reports whether path animates a constraint's influence, which clips bake into the constrained transforms.
func bakesInfluence(path string) bool {
	return strings.HasSuffix(path, ".influence") && strings.Contains(path, "constraints[")
}

// readConstraints reads the scene's object and bone constraint stacks, reporting what kiln does not evaluate.
func (bi *blendImport) readConstraints() {
	// Baking a modifier stack that reads constrained objects may have read them already (solvedAt).
	if bi.cons == nil {
		bi.cons = blendconstraint.Read(bi.sc)
	}
	for _, w := range bi.cons.Warnings {
		bi.bd.drop(w.Kind, w.Target, w.Detail)
	}
	// Clips are the actions objects play, so a constraint that moves its owner over time by itself, from a cache, a movie clip or a curve's path time, is baked only for an owner an action animates.
	for _, o := range bi.sc.Objects {
		if len(o.Anim.Actions()) > 0 {
			continue
		}
		if bi.cons.PathParented(o) && len(o.Parent.Anim.Actions()) == 0 && len(o.Parent.DataAnim.Actions()) > 0 {
			bi.bd.drop("animation", o.Name, fmt.Sprintf("its curve parent %s moves it along its path over time, which clips bake only for an object an action animates, or whose parent's does; it keeps the posed frame's place", o.Parent.Name))
		}
		stacks := [][]*blendconstraint.Constraint{bi.cons.Objects[o]}
		for _, cs := range bi.cons.Bones[o] {
			stacks = append(stacks, cs)
		}
		for _, cs := range stacks {
			for _, c := range cs {
				if !c.Off && timeDriven(bi.cons, c) {
					bi.bd.drop("animation", o.Name, fmt.Sprintf("its %s constraint %q moves it over time, which clips bake only for an object an action animates; it keeps the posed frame's place", c.Kind, c.Name))
				}
			}
		}
	}
}

// timeDriven reports whether c moves its owner as the frame changes whatever its targets do: a cache or motion tracking constraint, a Follow Path along a curve whose path time is animated, or one that follows a curve whose Wave modifier moves its control points.
func timeDriven(s *blendconstraint.Stacks, c *blendconstraint.Constraint) bool {
	switch c.Kind {
	case "transform_cache", "follow_track", "camera_solver", "object_solver":
		return true
	case "follow_path":
		if len(c.Targets) > 0 && c.Targets[0].Object != nil && len(c.Targets[0].Object.DataAnim.Actions()) > 0 {
			return true
		}
	}
	return s.PathWaves(c)
}

// constrainPose places the node of every constrained object, and the joint of every bone its constraints move when bones is set, where its constraints put it at state st. A node below a constrained one keeps its own matrix, as Blender's children follow their parent's constrained matrix, but for a bone that does not inherit its parent's rotation and scale fully, whose matrix relative to its parent then changes (constraintMoved).
func (bi *blendImport) constrainPose(st *blend.State, bones bool) {
	if !bi.cons.Any() {
		return
	}
	p := bi.cons.Solve(st)
	for _, o := range bi.sc.Objects {
		if len(bi.cons.Objects[o]) > 0 {
			if m, ok := bi.constrainedLocal(o, p); ok {
				bi.nodes[o].m = m
			}
		}
		if !bones || o.Armature == nil {
			continue
		}
		moved := bi.constraintMoved(o, nil)
		for j, b := range o.Armature.Bones {
			if moved[b] && j < len(bi.joints[o]) {
				bi.joints[o][j].m = jointLocal(o, b, p)
			}
		}
		if len(moved) > 0 && bi.posedBasis[o] != nil {
			bi.setSegments(o, solvedPoses(o, p), bi.posedBasis[o])
		}
	}
}

// solvedPoses is the pose matrix p puts each bone of armature object o at.
func solvedPoses(o *blend.Object, p *blendconstraint.Pose) map[*blend.Bone]polymesh.Mat4 {
	out := make(map[*blend.Bone]polymesh.Mat4, len(o.Armature.Bones))
	for _, b := range o.Armature.Bones {
		out[b] = p.Bones[o][b.Name]
	}
	return out
}

// constraintMoved is the bones of armature object o whose joints' matrices o's bone constraints change: the constrained bones follow accepts, nil for all of them, with every bone their IK and Spline IK constraints turn, and the bones below those that do not inherit their parent's rotation and scale fully, so that their pose relative to their parent's changes with it.
func (bi *blendImport) constraintMoved(o *blend.Object, follows func(b *blend.Bone, cs []*blendconstraint.Constraint) bool) map[*blend.Bone]bool {
	turned := map[*blend.Bone]bool{}
	for _, b := range o.Armature.Bones {
		cs := bi.cons.Bones[o][b.Name]
		if !anyOn(cs) || (follows != nil && !follows(b, cs)) {
			continue
		}
		for _, c := range cs {
			if c.Off {
				continue
			}
			for _, t := range c.Turns(b) {
				turned[t] = true
			}
		}
	}
	out := map[*blend.Bone]bool{}
	below := map[*blend.Bone]bool{}
	// Bones come after their parents.
	for _, b := range o.Armature.Bones {
		if turned[b] {
			out[b], below[b] = true, true
			continue
		}
		if b.Parent != nil && below[b.Parent] {
			below[b] = true
			out[b] = !b.InheritsFully()
		}
	}
	return out
}

// anyOn reports whether any constraint of cs is on.
func anyOn(cs []*blendconstraint.Constraint) bool {
	return slices.ContainsFunc(cs, func(c *blendconstraint.Constraint) bool { return !c.Off })
}

// clipMoves is what moves in a clip, by the actions it plays and what they carry with them through parents and constraints.
type clipMoves struct {
	bi *blendImport
	// played holds the objects the clip's actions animate, moved those whose world matrices can change, and bent the bones of each armature object that its constraints turn in the clip, with the bones below them.
	played, moved map[*blend.Object]bool
	bent          map[*blend.Object]map[*blend.Bone]bool
	depends       map[*blendconstraint.Constraint][]blendconstraint.Target
}

// clipMoves finds what moves in the clip that uses make, growing it from the objects the clip's actions animate until nothing more follows: an object follows its parent, or the bone it hangs from, or the path of its curve parent (pathMoves), and a constrained object or bone what its constraints read (follows).
func (bi *blendImport) clipMoves(uses []blendUse) *clipMoves {
	m := &clipMoves{bi: bi, played: map[*blend.Object]bool{}, moved: map[*blend.Object]bool{}, bent: map[*blend.Object]map[*blend.Bone]bool{}, depends: map[*blendconstraint.Constraint][]blendconstraint.Target{}}
	for _, u := range uses {
		if !u.keys {
			m.played[u.o], m.moved[u.o] = true, true
		}
	}
	for grown := true; grown; {
		grown = false
		for _, o := range bi.sc.Objects {
			if !m.moved[o] && (o.Parent != nil && m.moves(o.Parent, o.ParentBone) || m.pathMoves(o) || m.follows(o, nil, bi.cons.Objects[o])) {
				m.moved[o], grown = true, true
			}
			if len(bi.cons.Bones[o]) == 0 || o.Armature == nil {
				continue
			}
			joints := bi.constraintMoved(o, func(b *blend.Bone, cs []*blendconstraint.Constraint) bool { return m.follows(o, b, cs) })
			bent := map[*blend.Bone]bool{}
			for _, b := range o.Armature.Bones {
				if joints[b] || bent[b.Parent] {
					bent[b] = true
				}
			}
			if len(bent) > len(m.bent[o]) {
				m.bent[o], grown = bent, true
			}
		}
	}
	return m
}

// moves reports whether o, or the bone of it named when bone is not empty, moves in the clip.
func (m *clipMoves) moves(o *blend.Object, bone string) bool {
	if m.moved[o] || bone == "" {
		return m.moved[o]
	}
	for b := range m.bent[o] {
		if b.Name == bone {
			return true
		}
	}
	return false
}

// pathMoves reports whether the path that object o's curve parent moves it along changes in the clip with something the curve's modifiers read.
func (m *clipMoves) pathMoves(o *blend.Object) bool {
	return m.bi.cons.PathParented(o) && slices.ContainsFunc(m.bi.cons.PathReads(o.Parent), func(t blendconstraint.Target) bool { return m.moves(t.Object, t.Bone) })
}

// follows reports whether the place the constraints cs give their owner, o or its bone b, relative to its parent can change in the clip: always for an object the clip's actions animate, and otherwise when a constraint reads something that moves, or reads something that does not move with an owner that does. A bone does not move against its own armature, so one that reads only bones of it follows them alone.
func (m *clipMoves) follows(o *blend.Object, b *blend.Bone, cs []*blendconstraint.Constraint) bool {
	if !anyOn(cs) {
		return false
	}
	if m.played[o] || (b != nil && m.bent[o][b]) {
		return true
	}
	for _, c := range cs {
		if c.Off {
			continue
		}
		deps, ok := m.depends[c]
		if !ok {
			deps = m.bi.cons.Depends(c)
			m.depends[c] = deps
		}
		outside := len(deps) == 0 && c.InWorld()
		for _, d := range deps {
			if b != nil && d.Object == o {
				if d.Bone != "" && slices.ContainsFunc(o.Armature.Bones, func(t *blend.Bone) bool { return t.Name == d.Bone && m.bent[o][t] }) {
					return true
				}
				continue
			}
			if m.moves(d.Object, d.Bone) {
				return true
			}
			outside = true
		}
		// A constraint that moves its owner over time by itself is baked only for an object an action animates or whose target moves, as readConstraints reports.
		if m.moved[o] && outside && !timeDriven(m.bi.cons, c) {
			return true
		}
	}
	return false
}

// bakesInfluenceDriver reports whether path is the influence of a constraint of o that a clip bakes at the influence its driver gives it.
func (bi *blendImport) bakesInfluenceDriver(o *blend.Object, path string) bool {
	if !bakesInfluence(path) {
		return false
	}
	baked := func(cs []*blendconstraint.Constraint) bool {
		return slices.ContainsFunc(cs, func(c *blendconstraint.Constraint) bool { return bi.bakedCons[c] && c.Path+".influence" == path })
	}
	if baked(bi.cons.Objects[o]) {
		return true
	}
	for _, cs := range bi.cons.Bones[o] {
		if baked(cs) {
			return true
		}
	}
	return false
}

// constrainedLocal is the matrix of o's node that puts it at its constrained world matrix in p below its parent's node as p places it.
func (bi *blendImport) constrainedLocal(o *blend.Object, p *blendconstraint.Pose) (polymesh.Mat4, bool) {
	if bi.nodes[o] == nil {
		return polymesh.Mat4{}, false
	}
	parent := polymesh.Identity()
	switch {
	case o.Parent == nil || bi.nodes[o.Parent] == nil:
	case o.ParentBone != "" && o.Parent.Armature != nil && slices.ContainsFunc(o.Parent.Armature.Bones, func(b *blend.Bone) bool { return b.Name == o.ParentBone }):
		parent = p.World[o.Parent].Mul(p.Bones[o.Parent][o.ParentBone]).Mul(boneAxes)
	default:
		parent = p.World[o.Parent]
	}
	inv, ok := parent.Inverse()
	if !ok {
		return polymesh.Mat4{}, false
	}
	m := inv.Mul(p.World[o])
	if o.Parent != nil && o.ParentBone == "" && bi.oriented[o.Parent] {
		m = blendYUp.Mul(m)
	}
	if bi.oriented[o] {
		m = m.Mul(blendZUp)
	}
	return m, true
}

// jointLocal is the matrix of b's joint for the pose matrices in p: its pose relative to its parent bone's, in the bones' own axes.
func jointLocal(o *blend.Object, b *blend.Bone, p *blendconstraint.Pose) polymesh.Mat4 {
	poses := map[*blend.Bone]polymesh.Mat4{b: p.Bones[o][b.Name]}
	if b.Parent != nil {
		poses[b.Parent] = p.Bones[o][b.Parent.Name]
	}
	return jointMatrix(b, poses)
}

// otherPaths reports whether the translation, rotation and scale of matrices a and b differ.
func otherPaths(a, b polymesh.Mat4) [3]bool {
	const eps = 1e-5
	var out [3]bool
	for c := range 3 {
		la, lb := math.Hypot(math.Hypot(a[c*4], a[c*4+1]), a[c*4+2]), math.Hypot(math.Hypot(b[c*4], b[c*4+1]), b[c*4+2])
		out[0] = out[0] || math.Abs(a[12+c]-b[12+c]) > eps
		out[2] = out[2] || math.Abs(la-lb) > eps
		for r := range 3 {
			out[1] = out[1] || math.Abs(a[c*4+r]*lb-b[c*4+r]*la) > eps*la*lb
		}
	}
	return out
}

// constrainClip bakes into clip c, whose actions the uses play at frames, where their constraints put the constrained objects and bones that move with it (clipMoves), with the other bones of their IK chains and the bones below them that do not inherit their parent fully (constraintMoved). Each frame is the scene at that frame with the clip's actions set over the objects it animates, as its own channels set them.
func (bi *blendImport) constrainClip(c *ixClip, uses []blendUse, frames []float64) {
	if !bi.cons.Any() {
		return
	}
	m := bi.clipMoves(uses)
	bake := func(cs []*blendconstraint.Constraint) {
		if bi.bakedCons == nil {
			bi.bakedCons = map[*blendconstraint.Constraint]bool{}
		}
		for _, k := range cs {
			bi.bakedCons[k] = true
		}
	}
	type item struct {
		o *blend.Object
		b *blend.Bone
		n *ixNode
	}
	var items []item
	// bent holds the armature objects whose constraints move bones in the clip, whose B-Bones' segments are baked from the solved poses.
	var bent []*blend.Object
	for _, o := range bi.sc.Objects {
		if cs := bi.cons.Objects[o]; bi.nodes[o] != nil && m.follows(o, nil, cs) {
			items = append(items, item{o: o, n: bi.nodes[o]})
			bake(cs)
		} else if bi.cons.PathParented(o) && bi.nodes[o] != nil && (m.played[o] || m.played[o.Parent] || m.pathMoves(o)) {
			// Its curve parent's path time, or the path itself, can change over the clip.
			items = append(items, item{o: o, n: bi.nodes[o]})
		}
		if o.Armature == nil {
			continue
		}
		moved := bi.constraintMoved(o, func(b *blend.Bone, cs []*blendconstraint.Constraint) bool {
			if !m.follows(o, b, cs) {
				return false
			}
			bake(cs)
			return true
		})
		for j, b := range o.Armature.Bones {
			if moved[b] && j < len(bi.joints[o]) {
				items = append(items, item{o: o, b: b, n: bi.joints[o][j]})
			}
		}
		if len(moved) > 0 && len(bi.bbones[o]) > 0 {
			bent = append(bent, o)
		}
	}
	if len(items) == 0 || !bi.clipFits(c.name, len(frames), len(items)) {
		return
	}
	out := make([][]polymesh.Mat4, len(items))
	posed := make([][]map[*blend.Bone]polymesh.Mat4, len(bent))
	bases := make([][]func(b *blend.Bone) blend.Transform, len(bent))
	for _, f := range frames {
		st := bi.sc.Evaluate(f)
		for _, u := range uses {
			os := st.Objects[u.o]
			if u.keys || os == nil {
				continue
			}
			ch := u.slot.Channels()
			if len(ch.Object) > 0 {
				t, ok := bi.shown[u.o]
				if !ok {
					t = u.o.Transform
				}
				blend.Apply(ch.Object, f, &t)
				os.Transform = t
			}
			if u.o.Armature != nil && (len(ch.Bones) > 0 || len(ch.Object) == 0) {
				for _, b := range u.o.Armature.Bones {
					t := restPose
					t.RotMode = bonePose(u.o, b).RotMode
					blend.Apply(ch.Bones[b.Name], f, &t)
					os.Pose[b.Name] = t
				}
			}
		}
		p := bi.cons.Solve(st)
		for i, o := range bent {
			os := st.Objects[o]
			posed[i] = append(posed[i], solvedPoses(o, p))
			bases[i] = append(bases[i], func(b *blend.Bone) blend.Transform {
				if os != nil && os.RestPosition {
					return restPose
				}
				if os != nil {
					if t, ok := os.Pose[b.Name]; ok {
						return t
					}
				}
				return bonePose(o, b)
			})
		}
		for i, it := range items {
			if it.b != nil {
				out[i] = append(out[i], jointLocal(it.o, it.b, p))
				continue
			}
			m, _ := bi.constrainedLocal(it.o, p)
			out[i] = append(out[i], m)
		}
	}
	for i, it := range items {
		k := slices.IndexFunc(c.channels, func(ch ixChannel) bool { return ch.node == it.n })
		if k >= 0 {
			c.channels[k].matrices = out[i]
			c.channels[k].step = [3]bool{}
		} else {
			k = len(c.channels)
			c.channels = append(c.channels, ixChannel{node: it.n, matrices: out[i], optional: it.b == nil})
		}
		if ch := &c.channels[k]; ch.optional && len(ch.matrices) > 0 {
			// An object's path that holds is left out only where its node already has the value it holds.
			for p, other := range otherPaths(it.n.m, ch.matrices[0]) {
				ch.keyed[p] = ch.keyed[p] || other
			}
		}
	}
	for i, o := range bent {
		bi.segmentChannels(c, o, posed[i], bases[i])
	}
}
