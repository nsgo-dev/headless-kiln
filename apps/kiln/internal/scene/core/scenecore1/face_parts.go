package scenecore1

import (
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// facePartsName names the drawable AddFaceParts adds, and prefixes its materials.
const FacePartsName = "FaceParts"

// The joints AddFaceParts adds under the head when the rig has none: the jaw and the eyes, by the names VRM's humanoid bones take.
const (
	JawJoint      = "Jaw"
	RightEyeJoint = "RightEye"
	LeftEyeJoint  = "LeftEye"
)

func V32(p [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])}
}
