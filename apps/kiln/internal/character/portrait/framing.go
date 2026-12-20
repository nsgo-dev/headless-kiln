package portrait

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Framings are what a portrait's camera holds: the head alone, the head and shoulders, or the whole model.
const (
	FramingHead = "head"
	FramingBust = "bust"
	FramingFull = "full"
)

// Framings lists the framings in the order -framing names them.
var Framings = []string{FramingBust, FramingHead, FramingFull}

// Rig is what a model's framing is measured from: its Head joint and the one above it, the box of every vertex the head carries, and the eye joints a look turns.
type Rig struct {
	Head, Neck *scene3d.Node
	LeftEye    *scene3d.Node
	RightEye   *scene3d.Node
	// HeadBox bounds, at rest, the vertices whose strongest joint is Head or one below it, and every rigid mesh under Head.
	HeadBox math3d.AABB
}

// FindJoint returns the joint of b's skins named name, matching case and a namespace such as mixamorig: or Armature| loosely, or nil.
func FindJoint(b *scenemodel.Built, name string) *scene3d.Node {
	want := strings.ToLower(name)
	var loose *scene3d.Node
	for _, sk := range skins(b) {
		for _, j := range sk.Joints {
			if j == nil {
				continue
			}
			if j.Name == name {
				return j
			}
			n := strings.ToLower(j.Name)
			if i := strings.LastIndexAny(n, ":|"); i >= 0 {
				n = n[i+1:]
			}
			if loose == nil && n == want {
				loose = j
			}
		}
	}
	return loose
}

func skins(b *scenemodel.Built) []*scenemodel.Skin {
	out := slices.Clone(b.Skins)
	for _, d := range b.Drawables {
		if d != nil && d.Skin != nil && !slices.Contains(out, d.Skin) {
			out = append(out, d.Skin)
		}
	}
	return out
}

// MeasureRig finds head, its parent and the eye joints on b, and the box of what the head carries in its current pose. visible says whether a drawable draws.
func MeasureRig(b *scenemodel.Built, head string, visible func(*scenemodel.Drawable) bool) (*Rig, error) {
	h := FindJoint(b, head)
	if h == nil {
		return nil, fmt.Errorf("the model has no %q joint; portraits are framed from a rigged head (rig it with kiln rig, or name the joint with -head-bone)", head)
	}
	r := &Rig{Head: h, Neck: h.Parent(), LeftEye: FindJoint(b, "LeftEye"), RightEye: FindJoint(b, "RightEye")}
	box := math3d.AABBEmpty()
	carried := func(j *scene3d.Node) bool { return j != nil && (j == h || j.IsDescendantOf(h)) }
	var mats []math3d.Mat4
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !visible(d) {
			continue
		}
		rigid := d.Skin == nil
		if !rigid {
			mats = d.Skin.JointMatrices(mats[:0], nil)
		}
		wm := d.Node.WorldMatrix()
		for pi := range d.Parts {
			p := &d.Parts[pi]
			pos := p.Mesh.Positions
			skinned := !rigid && p.Skin != nil && len(p.Skin.Joints) == len(pos) && len(p.Skin.Weights) == len(pos)
			if !skinned {
				if carried(d.Node) {
					for _, v := range pos {
						box = box.ExpandPoint(wm.TransformPoint(v))
					}
				}
				continue
			}
			for v, at := range pos {
				js, ws := p.Skin.Joints[v], p.Skin.Weights[v]
				wv := [4]float32{ws.X, ws.Y, ws.Z, ws.W}
				top := 0
				for k := 1; k < 4; k++ {
					if wv[k] > wv[top] {
						top = k
					}
				}
				if int(js[top]) >= len(d.Skin.Joints) || !carried(d.Skin.Joints[js[top]]) {
					continue
				}
				box = box.ExpandPoint(blend(js, wv, mats).TransformPoint(at))
			}
		}
	}
	if box.Empty() {
		return nil, fmt.Errorf("no vertex follows the %q joint, so the head cannot be framed; skin the head to it", h.Name)
	}
	r.HeadBox = box
	return r, nil
}

func blend(js [4]uint16, ws [4]float32, mats []math3d.Mat4) math3d.Mat4 {
	var out math3d.Mat4
	var sum float32
	for k := range 4 {
		if ws[k] == 0 || int(js[k]) >= len(mats) {
			continue
		}
		sum += ws[k]
		for c := range 16 {
			out[c] += mats[js[k]][c] * ws[k]
		}
	}
	if sum == 0 {
		return math3d.Mat4Identity()
	}
	return out
}

// Point is a joint's place in the world in its current pose.
func Point(n *scene3d.Node) math3d.Vec3 {
	return n.WorldMatrix().TransformPoint(math3d.Vec3{})
}

// FrameBox is the box a portrait's camera fits for framing: the head's box with a little room for head turns; for a bust that box widened to the shoulders and lowered to mid-chest by the head's height below the neck joint; for full, model, the whole model.
func (r *Rig) FrameBox(framing string, model math3d.AABB) (math3d.AABB, error) {
	hb := r.HeadBox
	c := hb.Center()
	hh := hb.Max.Y - hb.Min.Y
	if !(hh > 0) {
		return math3d.AABB{}, fmt.Errorf("the head's box is flat")
	}
	switch framing {
	case FramingFull:
		return model, nil
	case FramingHead:
		pad := 0.08 * hh
		return math3d.AABB{
			Min: math3d.Vec3{X: hb.Min.X - pad, Y: hb.Min.Y - pad, Z: hb.Min.Z},
			Max: math3d.Vec3{X: hb.Max.X + pad, Y: hb.Max.Y + pad, Z: hb.Max.Z},
		}, nil
	case FramingBust:
		base := hb.Min.Y
		if r.Neck != nil {
			base = min(base, Point(r.Neck).Y)
		}
		half := float32(math.Max(1.25*float64(hh), float64(hb.Max.X-hb.Min.X)/2))
		return math3d.AABB{
			Min: math3d.Vec3{X: c.X - half, Y: base - 0.9*hh, Z: hb.Min.Z},
			Max: math3d.Vec3{X: c.X + half, Y: hb.Max.Y + 0.06*hh, Z: hb.Max.Z},
		}, nil
	}
	return math3d.AABB{}, fmt.Errorf("unknown framing %q, want %s", framing, strings.Join(Framings, ", "))
}

// TurnJoint turns joint by t, in degrees about the world's up, side and forward axes for a character facing +Z: yaw toward its own left (+X), pitch up, roll toward its own left shoulder. Roll applies first, then pitch, then yaw.
func TurnJoint(joint *scene3d.Node, t Turn) {
	q := math3d.QuatFromAxisAngle(math3d.Vec3{Y: 1}, rad(t.Yaw)).
		Mul(math3d.QuatFromAxisAngle(math3d.Vec3{X: 1}, -rad(t.Pitch))).
		Mul(math3d.QuatFromAxisAngle(math3d.Vec3{Z: 1}, -rad(t.Roll)))
	parent := math3d.QuatIdentity()
	if p := joint.Parent(); p != nil {
		parent = p.WorldTransform().Rot
	}
	joint.SetRotation(parent.Conj().Mul(q.Mul(joint.WorldTransform().Rot)).Norm())
}

func rad(deg float64) float32 { return float32(deg * math.Pi / 180) }
