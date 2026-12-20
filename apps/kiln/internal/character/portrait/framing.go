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

// Rig is what a model's framing is measured from: its Head joint, the eye joints a look turns, and the box of every vertex the head carries.
type Rig struct {
	Head     *scene3d.Node
	LeftEye  *scene3d.Node
	RightEye *scene3d.Node
	// HeadPoint is where the Head joint stands at rest, the bottom of the head as rigs place it.
	HeadPoint math3d.Vec3
	// HeadBox bounds, at rest, the vertices whose strongest joint is Head or one below it, and every rigid mesh under Head: the head with its hair.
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

// MeasureRig finds head and the eye joints on b, and the box of what the head carries in its current pose. visible says whether a drawable draws.
func MeasureRig(b *scenemodel.Built, head string, visible func(*scenemodel.Drawable) bool) (*Rig, error) {
	h := FindJoint(b, head)
	if h == nil {
		return nil, fmt.Errorf("the model has no %q joint; portraits are framed from a rigged head (rig it with kiln rig, or name the joint with -head-bone)", head)
	}
	r := &Rig{Head: h, LeftEye: FindJoint(b, "LeftEye"), RightEye: FindJoint(b, "RightEye"), HeadPoint: Point(h)}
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

// HeadHeight is the head's height: from the Head joint, where rigs put the base of the skull, to the crown.
func (r *Rig) HeadHeight() float32 { return r.HeadBox.Max.Y - r.HeadPoint.Y }

// FrameBox is the box a portrait's camera fits for framing, sized in head heights from the Head joint up, so hair falling past the chin does not loosen it: for head, the head from just under the joint to the crown; for bust, down to mid-chest and as wide as the shoulders; for full, model, the whole model.
func (r *Rig) FrameBox(framing string, model math3d.AABB) (math3d.AABB, error) {
	hh := r.HeadHeight()
	if !(hh > 0) {
		return math3d.AABB{}, fmt.Errorf("the head's vertices are not above its joint, so it cannot be framed")
	}
	x, y := r.HeadPoint.X, r.HeadPoint.Y
	box := func(half, below, above float32) math3d.AABB {
		return math3d.AABB{
			Min: math3d.Vec3{X: x - half*hh, Y: y - below*hh, Z: r.HeadBox.Min.Z},
			Max: math3d.Vec3{X: x + half*hh, Y: r.HeadBox.Max.Y + above*hh, Z: r.HeadBox.Max.Z},
		}
	}
	switch framing {
	case FramingFull:
		return model, nil
	case FramingHead:
		return box(0.62, 0.3, 0.06), nil
	case FramingBust:
		return box(1.1, 0.95, 0.08), nil
	}
	return math3d.AABB{}, fmt.Errorf("unknown framing %q, want %s", framing, strings.Join(Framings, ", "))
}

// frameMargin is how much room a portrait leaves around its framing box.
const frameMargin = 1.06

// Camera is the square perspective camera that looks at box's centre from azimuth yawDeg around world Y (0 from +Z) and elevation pitchDeg, standing back just far enough for every corner of box to fall inside its fovDeg field of view with a small margin. Unlike kiln icon's camera, which fits the sphere around a box, it fits the box itself, so a portrait's framing box fills it.
func Camera(box math3d.AABB, yawDeg, pitchDeg, fovDeg float64) *scene3d.Camera {
	az, el := yawDeg*math.Pi/180, pitchDeg*math.Pi/180
	dir := math3d.Vec3{X: float32(math.Cos(el) * math.Sin(az)), Y: float32(math.Sin(el)), Z: float32(math.Cos(el) * math.Cos(az))}.Norm()
	up := math3d.Vec3{Y: 1}
	if math.Abs(float64(dir.Y)) > 0.995 {
		up = math3d.Vec3{Z: -float32(math.Copysign(1, float64(dir.Y)))}
	}
	right := up.Cross(dir).Norm()
	camUp := dir.Cross(right).Norm()
	center := box.Center()
	t := math.Tan(fovDeg * math.Pi / 360)
	var dist, reach float64
	for i := range 8 {
		p := box.Min
		if i&1 != 0 {
			p.X = box.Max.X
		}
		if i&2 != 0 {
			p.Y = box.Max.Y
		}
		if i&4 != 0 {
			p.Z = box.Max.Z
		}
		off := p.Sub(center)
		x, y, z := math.Abs(float64(off.Dot(right))), math.Abs(float64(off.Dot(camUp))), float64(off.Dot(dir))
		dist = math.Max(dist, z+math.Max(x, y)*frameMargin/t)
		reach = math.Max(reach, float64(off.Len()))
	}
	dist = math.Max(dist, 1e-3)
	cam := scene3d.NewPerspectiveCamera(center.Add(dir.Scale(float32(dist))), float32(fovDeg*math.Pi/180), 1, float32(dist*0.01), float32(dist+reach*4+20))
	cam.LookAt(center, camUp)
	return cam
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
