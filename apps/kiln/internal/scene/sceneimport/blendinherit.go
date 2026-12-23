package sceneimport

import (
	"fmt"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/polymesh"
)

// unshearJoints hangs from its armature object's node each joint whose bone does not inherit its parent's rotation and scale fully, when its matrix relative to its parent bone's joint shears at the frame the scene is read at or in a clip and its matrix relative to the armature does not. glTF's translation, rotation and scale cannot hold a shear, and Blender poses such a bone from its parent's pose with the parent's scale taken out or turned, so that it often shears relative to the parent alone. Each joint's world matrices stay as they were, so its children keep theirs; the move is reported. A joint that shears in the armature's space too stays where it is, and the builder reports its shear.
func (bi *blendImport) unshearJoints() {
	for _, o := range bi.sc.Objects {
		an, joints := bi.nodes[o], bi.joints[o]
		if o.Armature == nil || an == nil || len(joints) < len(o.Armature.Bones) {
			continue
		}
		bones := o.Armature.Bones
		index := map[*blend.Bone]int{}
		for j, b := range bones {
			index[b] = j
		}
		// flat holds the joints that hang from the armature's node.
		flat := make([]bool, len(bones))
		for j, b := range bones {
			if b.Parent == nil {
				flat[j] = true
			}
		}
		// armature is joint j's matrix in the armature's space for the local matrix each joint has, by joint.
		var armature func(j int, local func(j int) polymesh.Mat4) polymesh.Mat4
		armature = func(j int, local func(j int) polymesh.Mat4) polymesh.Mat4 {
			if flat[j] {
				return local(j)
			}
			return armature(index[bones[j].Parent], local).Mul(local(j))
		}
		for j, b := range bones {
			if b.InheritsFully() {
				continue
			}
			p := index[b.Parent]
			still := func(k int) polymesh.Mat4 { return joints[k].m }
			sheared := shears(joints[j].m)
			m := armature(p, still).Mul(joints[j].m)
			free := !shears(m)
			// keyed holds, for each clip that keys the joint or a joint above it, the joint's matrices in the armature's space at the clip's times.
			keyed := map[int][]polymesh.Mat4{}
			for ci := range bi.ix.clips {
				c := &bi.ix.clips[ci]
				chans := map[int][]polymesh.Mat4{}
				for _, ch := range c.channels {
					for k, n := range joints {
						if ch.node == n && len(ch.matrices) == len(c.times) {
							chans[k] = ch.matrices
						}
					}
				}
				moves := false
				for k := j; ; k = index[bones[k].Parent] {
					if chans[k] != nil {
						moves = true
					}
					if flat[k] {
						break
					}
				}
				if !moves {
					continue
				}
				var out []polymesh.Mat4
				for t := range c.times {
					local := func(k int) polymesh.Mat4 {
						if ms := chans[k]; ms != nil {
							return ms[t]
						}
						return joints[k].m
					}
					sheared = sheared || shears(local(j))
					am := armature(j, local)
					free = free && !shears(am)
					out = append(out, am)
				}
				keyed[ci] = out
			}
			if !sheared || !free {
				continue
			}
			parent := joints[p]
			for k, kid := range parent.kids {
				if kid == joints[j] {
					parent.kids = append(parent.kids[:k], parent.kids[k+1:]...)
					break
				}
			}
			an.kids = append(an.kids, joints[j])
			joints[j].m = m
			for ci, ms := range keyed {
				c := &bi.ix.clips[ci]
				k := -1
				for i, ch := range c.channels {
					if ch.node == joints[j] {
						k = i
					}
				}
				if k < 0 {
					c.channels = append(c.channels, ixChannel{node: joints[j]})
					k = len(c.channels) - 1
				}
				c.channels[k].matrices, c.channels[k].step, c.channels[k].keyed = ms, [3]bool{}, [3]bool{true, true, true}
			}
			flat[j] = true
			bi.bd.drop("skin", joints[j].reported(), fmt.Sprintf("the joint hangs from the armature rather than from its parent bone %s, as glTF cannot hold how it inherits %s's %s relative to it", b.Parent.Name, b.Parent.Name, inherited(b)))
		}
	}
}

// inherited names what of its parent bone b does not inherit as it is: its rotation, its scale or both.
func inherited(b *blend.Bone) string {
	switch {
	case b.NoInheritRotation && b.InheritScale != blend.InheritScaleFull:
		return fmt.Sprintf("rotation and scale (Inherit Rotation off, Inherit Scale %s)", b.InheritScale)
	case b.NoInheritRotation:
		return "rotation (Inherit Rotation off)"
	}
	return fmt.Sprintf("scale (Inherit Scale %s)", b.InheritScale)
}
