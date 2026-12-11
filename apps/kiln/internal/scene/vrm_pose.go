package scene

import (
	"errors"
	"fmt"
	"math"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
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

func skinJoint(sk *scenemodel.Skin, name string) *scene3d.Node {
	for _, j := range sk.Joints {
		if j != nil && j.Name == name {
			return j
		}
	}
	return nil
}

// boneTurn is the shortest turn taking the direction from joint to child onto dir: its world axis and its angle in radians.
func boneTurn(joint, child *scene3d.Node, dir math3d.Vec3) (math3d.Vec3, float64) {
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
func turnJoint(joint *scene3d.Node, axis math3d.Vec3, angle float64) {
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
func turnBoneTo(joint, child *scene3d.Node, dir math3d.Vec3) float64 {
	axis, angle := boneTurn(joint, child, dir)
	turnJoint(joint, axis, angle)
	return angle * 180 / math.Pi
}

// shoulderShare is the share of an arm's raise its clavicle takes when it has one, as a shoulder shrugs when the arm lifts: the bend then spreads over two joints, so a puffed sleeve or a jacket weighted across the chest, the clavicle and the upper arm is not folded through itself at one.
const shoulderShare = 0.3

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

// PoseArmsT turns the arms of a humanoid kiln rig rigged out level to its sides, upper and lower arm in one line, and bakes that pose into its meshes, morph targets included, as their rest pose, with inverse bind matrices to match: the T-pose VRM 1.0 asks a humanoid to rest in. The clavicles take shoulderShare of each raise. It reports how far it turned the arms and how many triangles the bake stretched past TearStretch, which linear blend skinning does where the weights change sharply across a sleeve.
func PoseArmsT(b *scenemodel.Built) (PoseReport, error) {
	var rep PoseReport
	sk := humanoidSkin(b)
	if sk == nil {
		return rep, errors.New("t-pose: the model has no humanoid skin")
	}
	type capture struct {
		d *scenemodel.Drawable
		c *morphCapture
	}
	var caps []capture
	for _, d := range b.Drawables {
		if d != nil && d.Skin == sk && len(d.MorphTargetNames()) > 0 {
			c := captureMorphs(d)
			if c == nil {
				return rep, fmt.Errorf("t-pose: %s has morph targets that no longer fit its vertices", d.Object)
			}
			caps = append(caps, capture{d, c})
		}
	}
	for _, side := range []struct {
		name string
		dir  math3d.Vec3
	}{{"Left", math3d.Vec3{X: 1}}, {"Right", math3d.Vec3{X: -1}}} {
		upper, lower, hand := skinJoint(sk, side.name+"UpperArm"), skinJoint(sk, side.name+"LowerArm"), skinJoint(sk, side.name+"Hand")
		if upper == nil || lower == nil || hand == nil {
			return rep, fmt.Errorf("t-pose: the skin has no %sUpperArm, %sLowerArm and %sHand", side.name, side.name, side.name)
		}
		axis, angle := boneTurn(upper, lower, side.dir)
		if sh := upper.Parent(); sh != nil && sh == skinJoint(sk, side.name+"Shoulder") {
			turnJoint(sh, axis, shoulderShare*angle)
		}
		rep.Turned = math.Max(rep.Turned, angle*180/math.Pi)
		turnBoneTo(upper, lower, side.dir)
		turnBoneTo(lower, hand, side.dir)
	}
	jm := skinRestJointMatrices(sk)
	for _, d := range b.Drawables {
		if d == nil || d.Skin != sk || d.Skin.WorldSpace {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if p.Skin == nil || len(p.Skin.Joints) != len(p.Mesh.Positions) {
				continue
			}
			m := cloneMesh(p.Mesh)
			for v := range m.Positions {
				mv := blendRestMatrix(p.Skin.Joints[v], p.Skin.Weights[v], jm)
				m.Positions[v] = mv.TransformPoint(m.Positions[v])
				if v < len(m.Normals) {
					if n, ok := normalToWorld(mv, m.Normals[v]); ok {
						m.Normals[v] = n
					}
				}
				if v < len(m.Tangents) {
					t := m.Tangents[v]
					xyz := mv.Mat3().MulVec3(math3d.Vec3{X: t.X, Y: t.Y, Z: t.Z})
					if xyz.Len() > 0 {
						xyz = xyz.Norm()
					}
					m.Tangents[v] = math3d.Vec4{X: xyz.X, Y: xyz.Y, Z: xyz.Z, W: t.W}
				}
			}
			for _, c := range caps {
				if c.d != d {
					continue
				}
				for ti := range c.c.parts[pi].targets {
					t := &c.c.parts[pi].targets[ti]
					for v := range t.Positions {
						m3 := blendRestMatrix(p.Skin.Joints[v], p.Skin.Weights[v], jm).Mat3()
						t.Positions[v] = m3.MulVec3(t.Positions[v])
						if v < len(t.Normals) {
							t.Normals[v] = m3.MulVec3(t.Normals[v])
						}
					}
				}
			}
			rep.measureTears(p, m, sk)
			p.Mesh = m
		}
	}
	for i, j := range sk.Joints {
		if j == nil || i >= len(sk.InverseBind) {
			continue
		}
		inv, ok := j.WorldMatrix().Inverse()
		if !ok {
			return rep, errors.New("t-pose: a joint's posed matrix is not invertible")
		}
		sk.InverseBind[i] = inv
	}
	for _, c := range caps {
		for pi := range c.d.Parts {
			if err := c.d.SetMorphTargets(pi, c.c.parts[pi].targets); err != nil {
				return rep, err
			}
		}
		if err := c.d.SetMorphWeights(c.c.weights); err != nil {
			return rep, err
		}
	}
	return rep, nil
}

// measureTears counts the triangles of p that posed, as m, have an edge more than TearStretch longer or shorter than at rest, and keeps the joint they weigh on most.
func (rep *PoseReport) measureTears(p *scenemodel.Part, m render3d.Mesh, sk *scenemodel.Skin) {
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
	sk := humanoidSkin(b)
	if sk == nil {
		return 0, ""
	}
	worst, bone := 0.0, ""
	for _, side := range []struct {
		name string
		dir  math3d.Vec3
	}{{"Left", math3d.Vec3{X: 1}}, {"Right", math3d.Vec3{X: -1}}} {
		for _, pair := range [][2]string{{"UpperArm", "LowerArm"}, {"LowerArm", "Hand"}} {
			j, c := skinJoint(sk, side.name+pair[0]), skinJoint(sk, side.name+pair[1])
			if j == nil || c == nil {
				continue
			}
			if _, angle := boneTurn(j, c, side.dir); angle*180/math.Pi > worst {
				worst, bone = angle*180/math.Pi, side.name+pair[0]
			}
		}
	}
	return worst, bone
}
