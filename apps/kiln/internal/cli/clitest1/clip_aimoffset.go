package clitest1

import (
	"math"

	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// aofPose is a rig's model-space joint transforms for local.
type AofPose struct {
	Rig   *anim3d.Rig        `json:"-" yaml:"-" xml:"-"`
	Local []math3d.Transform `json:"-" yaml:"-" xml:"-"`
}

func (p AofPose) Global(j int) math3d.Transform {
	if q := p.Rig.Parent(j); q >= 0 {
		return p.Global(q).Mul(p.Local[j])
	}
	return p.Local[j]
}

// forward is joint j's turn of the character's forward, +Z, from its rest.
func (p AofPose) Forward(rest AofPose, j int) math3d.Vec3 {
	return p.Global(j).Rot.Mul(rest.Global(j).Rot.Inverse()).RotateVec3(math3d.Vec3{Z: 1}).Norm()
}

// aofAngle is the angle in degrees between rotations or unit directions.
func AofQuatAngle(q math3d.Quat) float64 {
	return 2 * math.Acos(math.Min(1, math.Abs(float64(q.Norm().W)))) * 180 / math.Pi
}
