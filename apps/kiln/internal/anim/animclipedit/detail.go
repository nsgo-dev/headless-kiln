package animclipedit

import (
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// detail is the layer Gait lays over a humanoid's body for the joints the 17 roles a gait drives leave still on a full VRM skeleton: the fingers, the wrists, the eyes and the jaw, and the face's blink shape. Each part is found by its VRM name and left out when the rig lacks it.
type Detail struct {
	rp    *RigPose
	jaw   int
	eyes  [2]int
	Hands [2]animcore.HandRig `json:"-" yaml:"-" xml:"-"`
	// face is the node whose mesh has a blink morph target, -1 without one; targets is its mesh's target count and blink the target's index.
	face, targets, blink int
	// Grip is how each finger joint of a hand that holds something is turned from its rest, as Turn takes it, whatever the pose's own curl; nil for an empty hand.
	Grip [2]map[int]math3d.Quat `json:"-" yaml:"-" xml:"-"`
}

// newDetail finds the detail layer's joints on rp's rig and the blink shape on doc's meshes.
func NewDetail(doc *gltf.Document, rp *RigPose, arms []animcore.GaitArm) *Detail {
	bone := func(name string) int {
		if j, ok := rp.Rig.BoneIndex(name); ok {
			return j
		}
		return -1
	}
	var skin map[int][][3]float64
	d := &Detail{rp: rp, jaw: bone("Jaw"), eyes: [2]int{bone("LeftEye"), bone("RightEye")}, face: -1}
	for i, side := range []string{"Left", "Right"} {
		h := animcore.HandRig{Hand: bone(side + "Hand"), Lower: bone(side + "LowerArm"), Hang: math3d.QuatIdentity()}
		for _, a := range arms {
			if (a.Side > 0) == (i == 0) {
				h.Hang = a.Hang
			}
		}
		d.Hands[i] = h
		if h.Hand < 0 || h.Lower < 0 {
			continue
		}
		at := func(n string) (math3d.Vec3, bool) {
			j := bone(side + n)
			if j < 0 {
				return math3d.Vec3{}, false
			}
			return rp.RestG[j].Pos, true
		}
		wrist := rp.RestG[h.Hand].Pos
		mid, ok1 := at("MiddleProximal")
		index, ok2 := at("IndexProximal")
		little, ok3 := at("LittleProximal")
		if !ok3 {
			// A cartoon hand has three fingers.
			little, ok3 = at("RingProximal")
		}
		thumb, ok4 := at("ThumbDistal")
		if !ok1 || !ok2 || !ok3 || !ok4 {
			continue
		}
		along := mid.Sub(wrist).Norm()
		across := index.Sub(little)
		across = across.Sub(along.Scale(across.Dot(along))).Norm()
		// The palm faces the side the thumb sits on.
		palm := along.Cross(across).Norm()
		if palm.Dot(thumb.Sub(wrist)) < 0 {
			palm = palm.Scale(-1)
		}
		// The four fingers curl about one axis, in parallel planes, so neighbours fold beside each other instead of converging; the thumb folds toward the palm about its own.
		curl := along.Cross(palm).Norm()
		d.Hands[i].Along, d.Hands[i].Across, d.Hands[i].Palm = along, across, palm
		for f, name := range animcore.DetailFingers {
			segs, fist := animcore.DetailFingerJoint, animcore.FingerFist
			if f == 0 {
				segs, fist = animcore.DetailThumbJoint, animcore.ThumbFist
			}
			fr := animcore.FingerRig{Name: name}
			for _, s := range segs {
				j := bone(side + name + s)
				if j < 0 {
					fr.Joints = nil
					break
				}
				fr.Joints = append(fr.Joints, j)
			}
			if len(fr.Joints) == 0 {
				continue
			}
			var dir math3d.Vec3
			for k, j := range fr.Joints {
				if k+1 < len(fr.Joints) {
					dir = rp.RestG[fr.Joints[k+1]].Pos.Sub(rp.RestG[j].Pos)
				}
				ax := curl
				if f == 0 {
					ax = dir.Cross(palm)
				}
				if ax.LenSq() < 1e-12 {
					fr.Joints = nil
					break
				}
				fr.Axes = append(fr.Axes, ax.Norm())
				fr.Fist = append(fr.Fist, fist[k]*math.Pi/180)
			}
			if len(fr.Joints) == 0 {
				continue
			}
			first := rp.RestG[fr.Joints[1]].Pos.Sub(rp.RestG[fr.Joints[0]].Pos)
			if ax := first.Cross(across); ax.LenSq() > 1e-12 {
				fr.FanAx, fr.Fan = ax.Norm(), animcore.FingerFan[f]*math.Pi/180
			}
			d.Hands[i].Fingers = append(d.Hands[i].Fingers, fr)
		}
		if len(d.Hands[i].Fingers) > 0 {
			if skin == nil {
				skin = SkinPoints(doc)
			}
			d.shut(&d.Hands[i], skin)
		}
	}
	for ni := range doc.Nodes {
		n := &doc.Nodes[ni]
		if n.Mesh < 0 || n.Mesh >= len(doc.Meshes) {
			continue
		}
		names := doc.Meshes[n.Mesh].MorphTargetNames()
		if b := slices.Index(names, "blink"); b >= 0 {
			d.face, d.targets, d.blink = ni, len(names), b
			break
		}
	}
	return d
}

// turn sets joint j's local rotation in local to turn q from its rest, q in rest model space relative to its parent's turn.
func (d *Detail) Turn(local []math3d.Transform, j int, q math3d.Quat) {
	rp := d.rp
	prest := math3d.QuatIdentity()
	if p := rp.Parents[j]; p >= 0 {
		prest = rp.RestG[p].Rot
	}
	local[j].Rot = prest.Inverse().Mul(q).Mul(rp.RestG[j].Rot).Norm()
}

// apply poses the detail joints in local at s.
func (d *Detail) Apply(local []math3d.Transform, s animcore.DetailState) {
	for _, e := range d.eyes {
		if e >= 0 {
			d.Turn(local, e, animcore.RotY(s.Yaw).Mul(animcore.RotX(-s.Pitch)))
		}
	}
	if d.jaw >= 0 {
		d.Turn(local, d.jaw, animcore.RotX(s.Jaw))
	}
	for i, h := range d.Hands {
		if h.Hand < 0 || h.Lower < 0 {
			continue
		}
		if s.Wrist[i] != 0 {
			d.Turn(local, h.Hand, h.Hang.Inverse().Mul(animcore.RotX(s.Wrist[i])).Mul(h.Hang))
		}
		if grip := d.Grip[i]; grip != nil {
			for _, fr := range h.Fingers {
				for _, j := range fr.Joints {
					if q, ok := grip[j]; ok {
						d.Turn(local, j, q)
					}
				}
			}
			continue
		}
		c := s.Hand[i]
		open := min(1, max(0, -c/0.15))
		for _, fr := range h.Fingers {
			for k, j := range fr.Joints {
				q := math3d.QuatFromAxisAngle(fr.Axes[k], float32(c*fr.Fist[k]))
				if c > 0 {
					q = math3d.QuatFromAxisAngle(fr.ShutAx[k], float32(Closing(c)*fr.Shut[k]))
				}
				if k == 0 && fr.Fan != 0 && open > 0 {
					q = math3d.QuatFromAxisAngle(fr.FanAx, float32(open*fr.Fan)).Mul(q)
				}
				d.Turn(local, j, q)
			}
		}
	}
}

// weights returns the blink channel of a clip keyed at times from the blink of each detail state, nil when the rig has no blink shape or the eyes never close.
func (d *Detail) Weights(states []animcore.DetailState) *scenecore2.GLBNodeChannel {
	if d.face < 0 || !slices.ContainsFunc(states, func(s animcore.DetailState) bool { return s.Blink > 0 }) {
		return nil
	}
	ch := &scenecore2.GLBNodeChannel{Node: d.face, Path: "weights", Values: make([]float32, 0, len(states)*d.targets)}
	for _, s := range states {
		w := make([]float32, d.targets)
		w[d.blink] = float32(min(1, max(0, s.Blink)))
		ch.Values = append(ch.Values, w...)
	}
	return ch
}
