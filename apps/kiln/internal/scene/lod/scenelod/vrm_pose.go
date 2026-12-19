package scenelod

import (
	"math"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// fromTo is the shortest rotation taking unit vector a to unit vector b.
func fromTo(a, b math3d.Vec3) math3d.Quat {
	d := float64(a.Dot(b))
	if d > 1-1e-9 {
		return math3d.QuatIdentity()
	}
	axis := a.Cross(b)
	if axis.Len() < 1e-6 {
		// Opposite: any axis perpendicular to a.
		axis = a.Cross(math3d.Vec3{Y: 1})
		if axis.Len() < 1e-6 {
			axis = a.Cross(math3d.Vec3{Z: 1})
		}
	}
	return math3d.QuatFromAxisAngle(axis.Norm(), float32(math.Acos(math.Max(-1, math.Min(1, d)))))
}

func InternalSkinJoint(sk *scenemodel.Skin, name string) *scene3d.Node {
	for _, j := range sk.Joints {
		if j != nil && j.Name == name {
			return j
		}
	}
	return nil
}

// boneTurn is the shortest turn taking the direction from joint to child onto dir: its world axis and its angle in radians.
func BoneTurn(joint, child *scene3d.Node, dir math3d.Vec3) (math3d.Vec3, float64) {
	from := child.WorldMatrix().TransformPoint(math3d.Vec3{}).Sub(joint.WorldMatrix().TransformPoint(math3d.Vec3{}))
	if from.Len() == 0 {
		return math3d.Vec3{}, 0
	}
	from = from.Norm()
	angle := math.Acos(math.Max(-1, math.Min(1, float64(from.Dot(dir)))))
	axis := from.Cross(dir)
	if axis.Len() < 1e-6 {
		if angle < 1e-6 {
			return math3d.Vec3{}, 0
		}
		axis = from.Cross(math3d.Vec3{Y: 1})
		if axis.Len() < 1e-6 {
			axis = from.Cross(math3d.Vec3{Z: 1})
		}
	}
	return axis.Norm(), angle
}

// turnJoint turns joint by angle radians about axis in the world, keeping its parent where it is.
func TurnJoint(joint *scene3d.Node, axis math3d.Vec3, angle float64) {
	if angle == 0 {
		return
	}
	q := math3d.QuatFromAxisAngle(axis, float32(angle))
	parent := math3d.QuatIdentity()
	if p := joint.Parent(); p != nil {
		parent = p.WorldTransform().Rot
	}
	joint.SetRotation(parent.Conj().Mul(q.Mul(joint.WorldTransform().Rot)).Norm())
}

// turnBoneTo turns joint so the direction from it to child points along dir, keeping its parent where it is, and returns the turn in degrees.
func TurnBoneTo(joint, child *scene3d.Node, dir math3d.Vec3) float64 {
	axis, angle := BoneTurn(joint, child, dir)
	TurnJoint(joint, axis, angle)
	return angle * 180 / math.Pi
}

// shoulderShare is the share of an arm's raise its clavicle takes when it has one, as a shoulder shrugs when the arm lifts: the bend then spreads over two joints, so a puffed sleeve or a jacket weighted across the chest, the clavicle and the upper arm is not folded through itself at one.
const ShoulderShare = 0.3

// TearStretch is how far a triangle's edge may stretch or shrink, as a factor, in the T-pose bake before the bake counts it as torn: an armpit stretches some edges past twice their length in any blend-skinned raise, a torn sleeve past three times.
const TearStretch = 3.0

// PoseReport says how PoseArmsT turned the arms and how the mesh took it.
type PoseReport struct {
	// Turned is how far, in degrees, the upper arms turned at most, clavicle and upper arm together.
	Turned float64
	// Torn is how many triangles of the skinned meshes had an edge stretch or shrink by more than TearStretch, of Triangles.
	Torn, Triangles int
	// Worst is the joint whose vertices the torn triangles weigh on most.
	Worst string
	load  map[string]float64
}

// measureTears counts the triangles of p that posed, as m, have an edge more than TearStretch longer or shorter than at rest, and keeps the joint they weigh on most.
func (rep *PoseReport) MeasureTears(p *scenemodel.Part, m render3d.Mesh, sk *scenemodel.Skin) {
	rest := p.Mesh.Positions
	idx := p.Mesh.Indices
	if rep.load == nil {
		rep.load = map[string]float64{}
	}
	for t := 0; t+2 < len(idx); t += 3 {
		torn := false
		for e := range 3 {
			a, b := idx[t+e], idx[t+(e+1)%3]
			if int(a) >= len(rest) || int(b) >= len(rest) {
				continue
			}
			r := rest[a].Sub(rest[b]).Len()
			q := m.Positions[a].Sub(m.Positions[b]).Len()
			if r > 1e-7 && (q > TearStretch*r || q*TearStretch < r) {
				torn = true
			}
		}
		if !torn {
			continue
		}
		rep.Torn++
		for e := range 3 {
			v := idx[t+e]
			w := p.Skin.Weights[v]
			for k, x := range [4]float32{w.X, w.Y, w.Z, w.W} {
				if j := int(p.Skin.Joints[v][k]); x > 0 && j < len(sk.Joints) && sk.Joints[j] != nil {
					rep.load[sk.Joints[j].Name] += float64(x)
				}
			}
		}
	}
	rep.Triangles += len(idx) / 3
	best := 0.0
	for j, w := range rep.load {
		if w > best || (w == best && j < rep.Worst) {
			best, rep.Worst = w, j
		}
	}
}

// ArmsOffT returns how far, in degrees, the upper or lower arms of a humanoid kiln rig rigged lie off its sides' X axis at most, which VRM 1.0 requires a humanoid's rest pose to lay them along, and the bone that does.
func ArmsOffT(b *scenemodel.Built) (float64, string) {
	sk := HumanoidSkin(b)
	if sk == nil {
		return 0, ""
	}
	worst, bone := 0.0, ""
	for _, side := range []struct {
		name string
		dir  math3d.Vec3
	}{{"Left", math3d.Vec3{X: 1}}, {"Right", math3d.Vec3{X: -1}}} {
		for _, pair := range [][2]string{{"UpperArm", "LowerArm"}, {"LowerArm", "Hand"}} {
			j, c := InternalSkinJoint(sk, side.name+pair[0]), InternalSkinJoint(sk, side.name+pair[1])
			if j == nil || c == nil {
				continue
			}
			if _, angle := BoneTurn(j, c, side.dir); angle*180/math.Pi > worst {
				worst, bone = angle*180/math.Pi, side.name+pair[0]
			}
		}
	}
	return worst, bone
}
