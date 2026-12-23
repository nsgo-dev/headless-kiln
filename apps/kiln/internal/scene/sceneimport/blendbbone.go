package sceneimport

import (
	"fmt"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendbbone"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/polymesh"
)

// bboneJoints holds, for each B-Bone of an armature object that deforms, the index in the object's joints (blendImport.joints) of the first of its segment ends' joints, which follow its bones' own.
type bboneJoints map[*blend.Bone]int

// addSegments adds below armature object o's node n a joint per segment end (blendbbone.Segments) of each of its deforming B-Bones, at its rest in the armature's space, after the bones' joints in out, and returns out with them. A mesh the bone deforms weighs on these joints rather than the bone's (bboneWeights), as Blender's B-Bones deform it along their curve. They hang from the armature rather than their bone's joint because a segment end of a bone scaled unevenly stands sheared in the bone's axes, which a joint's translation, rotation and scale cannot hold, though not in the armature's.
func (bi *blendImport) addSegments(o *blend.Object, n *ixNode, out []*ixNode) []*ixNode {
	for _, b := range o.Armature.Bones {
		if b.BBone.Segments < 2 || !b.Deform {
			continue
		}
		if bi.bbones[o] == nil {
			bi.bbones[o] = bboneJoints{}
		}
		bi.bbones[o][b] = len(out)
		for i, s := range blendbbone.Segments(o.Armature, b, nil) {
			sn := &ixNode{name: fmt.Sprintf("%s.bbone%d", b.Name, i), label: fmt.Sprintf("%s:%s.bbone%d", o.Name, b.Name, i), m: segmentJoint(b.Rest, s)}
			n.kids = append(n.kids, sn)
			out = append(out, sn)
		}
		if b.BBone.Curved {
			bi.bd.drop("skin", o.Name+":"+b.Name, "the B-Bone maps vertices along its curve (Vertex Mapping Curved), which kiln maps along the straight bone")
		}
	}
	return out
}

// segmentJoint is the matrix of a segment end's joint below its armature's node, in the bones' own axes, for its bone's matrix m in the armature's space and the segment's matrix s in the bone's.
func segmentJoint(m, s polymesh.Mat4) polymesh.Mat4 {
	return m.Mul(s).Mul(boneAxes)
}

// bboneIBMs is the inverse bind matrices of armature object sk's segment end joints, in their order, for its world matrix: each segment end's rest in the world, in the bones' own axes.
func (bi *blendImport) bboneIBMs(sk *blend.Object) []polymesh.Mat4 {
	var out []polymesh.Mat4
	for _, b := range sk.Armature.Bones {
		if _, ok := bi.bbones[sk][b]; !ok {
			continue
		}
		for _, s := range blendbbone.Segments(sk.Armature, b, nil) {
			inv, ok := sk.World.Mul(b.Rest).Mul(s).Mul(boneAxes).Inverse()
			if !ok {
				inv = polymesh.Identity()
			}
			out = append(out, inv)
		}
	}
	return out
}

// bboneWeights moves each influence in ws on the joint of a B-Bone of armature object sk onto the joints of the two segment ends either side of where the vertex, at p in the armature's space, lies along the bone (blendbbone.Weights).
func (bi *blendImport) bboneWeights(sk *blend.Object, p [3]float64, ws []ixInfluence) []ixInfluence {
	segs := bi.bbones[sk]
	if len(segs) == 0 {
		return ws
	}
	var out []ixInfluence
	for _, x := range ws {
		b := sk.Armature.Bones[x.joint]
		first, ok := segs[b]
		if !ok {
			out = append(out, x)
			continue
		}
		i, wi, k, wk := blendbbone.Weights(b, p, x.weight)
		for _, y := range []ixInfluence{{joint: first + i, weight: wi}, {joint: first + k, weight: wk}} {
			if y.weight > 0 {
				out = append(out, y)
			}
		}
	}
	return out
}

// segmentMatrices is the matrix of each segment end joint of armature object o, by its index in o's joints, for the bones' pose matrices poses and pose bases basis. A B-Bone whose roll reads the twist of a handle bone whose pose shears is reported, as kiln measures that twist otherwise than Blender.
func (bi *blendImport) segmentMatrices(o *blend.Object, poses map[*blend.Bone]polymesh.Mat4, basis func(b *blend.Bone) blend.Transform) map[int]polymesh.Mat4 {
	segs := bi.bbones[o]
	if len(segs) == 0 {
		return nil
	}
	p := &blendbbone.Pose{Matrix: func(b *blend.Bone) blend.Mat4 { return poses[b] }, Basis: basis}
	out := map[int]polymesh.Mat4{}
	for _, b := range o.Armature.Bones {
		first, ok := segs[b]
		if !ok {
			continue
		}
		for i, s := range blendbbone.Segments(o.Armature, b, p) {
			out[first+i] = segmentJoint(poses[b], s)
		}
		if blendbbone.Sheared(o.Armature, b, p) {
			bi.bd.drop("skin", o.Name+":"+b.Name, "the B-Bone rolls by the twist of a handle bone whose pose shears, which kiln measures in the handle's sheared axes where Blender measures it otherwise, so the curve's roll differs")
		}
	}
	return out
}

// setSegments sets the matrices of armature object o's segment end joints for the bones' pose matrices poses and pose bases basis.
func (bi *blendImport) setSegments(o *blend.Object, poses map[*blend.Bone]polymesh.Mat4, basis func(b *blend.Bone) blend.Transform) {
	for j, m := range bi.segmentMatrices(o, poses, basis) {
		if j < len(bi.joints[o]) {
			bi.joints[o][j].m = m
		}
	}
}

// segmentChannels keys in clip c the segment end joints of armature object o at each pose in poses, with the pose bases basis gives at the same frame, replacing any channel c has for them.
func (bi *blendImport) segmentChannels(c *ixClip, o *blend.Object, poses []map[*blend.Bone]polymesh.Mat4, basis []func(b *blend.Bone) blend.Transform) {
	if len(bi.bbones[o]) == 0 {
		return
	}
	byJoint := map[int][]polymesh.Mat4{}
	for f := range poses {
		for j, m := range bi.segmentMatrices(o, poses[f], basis[f]) {
			byJoint[j] = append(byJoint[j], m)
		}
	}
	for j := range bi.joints[o] {
		ms, ok := byJoint[j]
		if !ok {
			continue
		}
		n := bi.joints[o][j]
		ch := ixChannel{node: n, matrices: ms, keyed: [3]bool{true, true, true}}
		found := false
		for k := range c.channels {
			if c.channels[k].node == n {
				c.channels[k], found = ch, true
				break
			}
		}
		if !found {
			c.channels = append(c.channels, ch)
		}
	}
}
