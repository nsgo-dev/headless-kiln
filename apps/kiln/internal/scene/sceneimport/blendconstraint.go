package sceneimport

import (
	"fmt"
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
				if !c.Off && timeDriven(c) {
					bi.bd.drop("animation", o.Name, fmt.Sprintf("its %s constraint %q moves it over time, which clips bake only for an object an action animates; it keeps the posed frame's place", c.Kind, c.Name))
				}
			}
		}
	}
}

// timeDriven reports whether c moves its owner as the frame changes whatever its targets do: a cache or motion tracking constraint, or a Follow Path along a curve whose path time is animated.
func timeDriven(c *blendconstraint.Constraint) bool {
	switch c.Kind {
	case "transform_cache", "follow_track", "camera_solver", "object_solver":
		return true
	case "follow_path":
		return len(c.Targets) > 0 && c.Targets[0].Object != nil && len(c.Targets[0].Object.DataAnim.Actions()) > 0
	}
	return false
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

// constraintMoved is the bones of armature object o whose joints' matrices o's bone constraints change: the constrained bones follow accepts, nil for all of them, and the bones below them that do not inherit their parent's rotation and scale fully, so that their pose relative to their parent's changes with it.
func (bi *blendImport) constraintMoved(o *blend.Object, follows func(cs []*blendconstraint.Constraint) bool) map[*blend.Bone]bool {
	out := map[*blend.Bone]bool{}
	below := map[*blend.Bone]bool{}
	// Bones come after their parents.
	for _, b := range o.Armature.Bones {
		if cs := bi.cons.Bones[o][b.Name]; len(cs) > 0 && (follows == nil || follows(cs)) {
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

// constrainClip bakes into clip c, whose actions the uses play at frames, where their constraints put the constrained objects and bones that move with it: those the clip animates and those that read a target it animates, with the bones below them that do not inherit their parent fully (constraintMoved). Each frame is the scene at that frame with the clip's actions set over the objects it animates, as its own channels set them.
func (bi *blendImport) constrainClip(c *ixClip, uses []blendUse, frames []float64) {
	if !bi.cons.Any() {
		return
	}
	moved := map[*blend.Object]bool{}
	for _, u := range uses {
		if !u.keys {
			moved[u.o] = true
		}
	}
	follows := func(o *blend.Object, cs []*blendconstraint.Constraint) bool {
		if moved[o] {
			return true
		}
		for _, k := range cs {
			for _, t := range k.Targets {
				if moved[t.Object] {
					return true
				}
			}
		}
		return false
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
		if cs := bi.cons.Objects[o]; len(cs) > 0 && bi.nodes[o] != nil && follows(o, cs) {
			items = append(items, item{o: o, n: bi.nodes[o]})
		} else if bi.cons.PathParented(o) && bi.nodes[o] != nil && (moved[o] || moved[o.Parent]) {
			// Its curve parent's path time can change over the clip.
			items = append(items, item{o: o, n: bi.nodes[o]})
		}
		if o.Armature == nil {
			continue
		}
		moved := bi.constraintMoved(o, func(cs []*blendconstraint.Constraint) bool { return follows(o, cs) })
		for j, b := range o.Armature.Bones {
			if moved[b] && j < len(bi.joints[o]) {
				items = append(items, item{o: o, b: b, n: bi.joints[o][j]})
			}
		}
		if len(moved) > 0 && len(bi.bbones[o]) > 0 {
			bent = append(bent, o)
		}
	}
	if len(items) == 0 {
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
		if k := slices.IndexFunc(c.channels, func(ch ixChannel) bool { return ch.node == it.n }); k >= 0 {
			c.channels[k].matrices = out[i]
			c.channels[k].step = [3]bool{}
			continue
		}
		c.channels = append(c.channels, ixChannel{node: it.n, matrices: out[i], optional: it.b == nil})
	}
	for i, o := range bent {
		bi.segmentChannels(c, o, posed[i], bases[i])
	}
}
