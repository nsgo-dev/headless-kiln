package scenemesh

import (
	"errors"
	"fmt"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// PoseArmsT turns the arms of a humanoid kiln rig rigged out level to its sides, upper and lower arm in one line, and bakes that pose into its meshes, morph targets included, as their rest pose, with inverse bind matrices to match: the T-pose VRM 1.0 asks a humanoid to rest in. The clavicles take shoulderShare of each raise. It reports how far it turned the arms and how many triangles the bake stretched past TearStretch, which linear blend skinning does where the weights change sharply across a sleeve.
func PoseArmsT(b *scenemodel.Built) (scenelod.PoseReport, error) {
	var rep scenelod.PoseReport
	sk := scenelod.HumanoidSkin(b)
	if sk == nil {
		return rep, errors.New("t-pose: the model has no humanoid skin")
	}
	type capture struct {
		d *scenemodel.Drawable
		c *MorphCapture
	}
	var caps []capture
	for _, d := range b.Drawables {
		if d != nil && d.Skin == sk && len(d.MorphTargetNames()) > 0 {
			c := CaptureMorphs(d)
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
		upper, lower, hand := scenelod.InternalSkinJoint(sk, side.name+"UpperArm"), scenelod.InternalSkinJoint(sk, side.name+"LowerArm"), scenelod.InternalSkinJoint(sk, side.name+"Hand")
		if upper == nil || lower == nil || hand == nil {
			return rep, fmt.Errorf("t-pose: the skin has no %sUpperArm, %sLowerArm and %sHand", side.name, side.name, side.name)
		}
		axis, angle := scenelod.BoneTurn(upper, lower, side.dir)
		if sh := upper.Parent(); sh != nil && sh == scenelod.InternalSkinJoint(sk, side.name+"Shoulder") {
			scenelod.TurnJoint(sh, axis, scenelod.ShoulderShare*angle)
		}
		rep.Turned = math.Max(rep.Turned, angle*180/math.Pi)
		scenelod.TurnBoneTo(upper, lower, side.dir)
		scenelod.TurnBoneTo(lower, hand, side.dir)
	}
	jm := scenecore2.SkinRestJointMatrices(sk)
	for _, d := range b.Drawables {
		if d == nil || d.Skin != sk || d.Skin.WorldSpace {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if p.Skin == nil || len(p.Skin.Joints) != len(p.Mesh.Positions) {
				continue
			}
			m := scenecore2.CloneMesh(p.Mesh)
			for v := range m.Positions {
				mv := scenecore2.BlendRestMatrix(p.Skin.Joints[v], p.Skin.Weights[v], jm)
				m.Positions[v] = mv.TransformPoint(m.Positions[v])
				if v < len(m.Normals) {
					if n, ok := scenecore3.NormalToWorld(mv, m.Normals[v]); ok {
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
				for ti := range c.c.Parts[pi].Targets {
					t := &c.c.Parts[pi].Targets[ti]
					for v := range t.Positions {
						m3 := scenecore2.BlendRestMatrix(p.Skin.Joints[v], p.Skin.Weights[v], jm).Mat3()
						t.Positions[v] = m3.MulVec3(t.Positions[v])
						if v < len(t.Normals) {
							t.Normals[v] = m3.MulVec3(t.Normals[v])
						}
					}
				}
			}
			rep.MeasureTears(p, m, sk)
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
			if err := c.d.SetMorphTargets(pi, c.c.Parts[pi].Targets); err != nil {
				return rep, err
			}
		}
		if err := c.d.SetMorphWeights(c.c.Weights); err != nil {
			return rep, err
		}
	}
	return rep, nil
}
