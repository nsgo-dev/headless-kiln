package animslice

import (
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// Anchors of ConcatAnimGLB.
const (
	// ConcatAnchorTravel starts each clip of a rig where the one before it has carried the body.
	ConcatAnchorTravel = "travel"
	// ConcatAnchorNone plays each clip at the place it was authored.
	ConcatAnchorNone = "none"
)

// acncTravelShare is the share of the hips' height a clip must cover for its motion over the ground to count as travel, as clip looping judges it.
const acncTravelShare = 0.25

// acncTravel carries a rig's root travel over the seams of a montage: segment i plays offset[i] further over the ground.
type acncTravel struct {
	doc *gltf.Document
	// body is the joint whose place over the ground is carried, the hips where the rig has them; mover is the highest node above it, or it, whose translation a clip keys, which takes the offset.
	body, mover int
	offset      []math3d.Vec3
}

// acncCarryTravel returns the offsets that keep the body moving on from clip to clip, or nil when no clip of a rig travels. Segments must be scheduled already; consecutive ones line up at the middle of their overlap, so two clips of the same speed keep it through the crossfade.
func acncCarryTravel(doc *gltf.Document, segments []acncResolvedSegment) *acncTravel {
	body, height := acncBody(doc, segments)
	if body < 0 {
		return nil
	}
	tr := &acncTravel{doc: doc, body: body, mover: -1}
	for n, hops := body, 0; n >= 0 && n < len(doc.Nodes) && hops <= len(doc.Nodes); n, hops = doc.Nodes[n].Parent, hops+1 {
		for _, seg := range segments {
			if _, ok := seg.channels[acncChannelKey{node: n, path: gltf.PathTranslation}]; ok {
				tr.mover = n
				break
			}
		}
	}
	if tr.mover < 0 {
		return nil
	}
	travels := false
	for _, seg := range segments {
		d := tr.place(seg, seg.duration).Sub(tr.place(seg, 0))
		travels = travels || math.Hypot(float64(d.X), float64(d.Z)) > acncTravelShare*height
	}
	if !travels {
		return nil
	}
	tr.offset = make([]math3d.Vec3, len(segments))
	for i := 1; i < len(segments); i++ {
		prev, seg := segments[i-1], segments[i]
		half := seg.blendIn / 2
		d := tr.place(prev, prev.duration-half).Add(tr.offset[i-1]).Sub(tr.place(seg, half))
		d.Y = 0
		tr.offset[i] = d
	}
	return tr
}

// acncBody returns the joint that stands for where a rig's body is, and the height the hips stand at: the hips, else the root motion node of the first clip that has one on or above the skeleton. It returns -1 for a model that is no rig, whose parts have no travel to carry.
func acncBody(doc *gltf.Document, segments []acncResolvedSegment) (int, float64) {
	if len(doc.Skins) == 0 {
		return -1, 0
	}
	rest := acncResolvedSegment{}
	tr := acncTravel{doc: doc}
	placeAt := func(node int) math3d.Vec3 {
		tr.body = node
		return tr.place(rest, 0)
	}
	if rig, err := anim3d.NewRigAllSkins(doc); err == nil {
		if name := animcore.InferredBoneMap(doc, rig).Bones["Hips"]; name != "" {
			if j, ok := rig.BoneIndex(name); ok {
				if h := float64(placeAt(j).Y); h > 0 {
					return j, h
				}
			}
		}
	}
	// A creature's or a prop's skeleton has no hips: half its height at rest stands for theirs.
	lo, hi := math.Inf(1), math.Inf(-1)
	above := map[int]bool{}
	for _, skin := range doc.Skins {
		for _, j := range skin.Joints {
			if j < 0 || j >= len(doc.Nodes) {
				continue
			}
			y := float64(placeAt(j).Y)
			lo, hi = min(lo, y), max(hi, y)
			for n := j; n >= 0 && n < len(doc.Nodes) && !above[n]; n = doc.Nodes[n].Parent {
				above[n] = true
			}
		}
	}
	for _, seg := range segments {
		if n, err := RootMotionNode(doc, seg.anim, ""); err == nil && above[n] {
			return n, max(0, hi-lo) / 2
		}
	}
	return -1, 0
}

// world returns node's model space transform in seg at localT, rest values standing in for what the clip does not key; a node below 0 is the scene itself.
func (tr *acncTravel) world(seg acncResolvedSegment, node int, localT float64) math3d.Mat4 {
	var chain []int
	for n := node; n >= 0 && n < len(tr.doc.Nodes) && len(chain) <= len(tr.doc.Nodes); n = tr.doc.Nodes[n].Parent {
		chain = append(chain, n)
	}
	m := math3d.Mat4Identity()
	for _, n := range slices.Backward(chain) {
		sample := func(path gltf.TargetPath, stride int) []float32 {
			return acncSampleSegment(seg, acncChannelKey{node: n, path: path}, localT, acncRestValue(tr.doc, n, path, stride))
		}
		t, r, s := sample(gltf.PathTranslation, 3), sample(gltf.PathRotation, 4), sample(gltf.PathScale, 3)
		m = m.Mul(math3d.Transform{
			Pos:   math3d.Vec3{X: t[0], Y: t[1], Z: t[2]},
			Rot:   math3d.Quat{X: r[0], Y: r[1], Z: r[2], W: r[3]}.Norm(),
			Scale: math3d.Vec3{X: s[0], Y: s[1], Z: s[2]},
		}.ToMat4())
	}
	return m
}

func (tr *acncTravel) place(seg acncResolvedSegment, localT float64) math3d.Vec3 {
	return tr.world(seg, tr.body, localT).TransformPoint(math3d.Vec3{})
}

// shift adds segment i's offset to v, the mover's translation in it at localT, in the mover's parent's space.
func (tr *acncTravel) shift(i int, seg acncResolvedSegment, key acncChannelKey, localT float64, v []float32) []float32 {
	if tr == nil || key.node != tr.mover || key.path != gltf.PathTranslation || tr.offset[i] == (math3d.Vec3{}) {
		return v
	}
	inv, ok := tr.world(seg, tr.doc.Nodes[tr.mover].Parent, localT).Inverse()
	if !ok {
		return v
	}
	d := inv.TransformDir(tr.offset[i])
	return []float32{v[0] + d.X, v[1] + d.Y, v[2] + d.Z}
}
