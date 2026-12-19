package scenecore4

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// alignedBoneWorldRot builds a deterministic right-handed world rotation whose local
// +Y (axis == "+y") or +Z (axis == "+z") axis points along unit vector dir.
func AlignedBoneWorldRot(dir math3d.Vec3, axis string) math3d.Quat {
	dir = dir.Norm()
	var xAxis, yAxis, zAxis math3d.Vec3
	switch axis {
	case "+z":
		zAxis = dir
		ref := math3d.Vec3{Y: 1}
		if math.Abs(float64(zAxis.Dot(ref))) > 0.999 {
			ref = math3d.Vec3{X: 1}
		}
		xAxis = ref.Cross(zAxis).Norm()
		yAxis = zAxis.Cross(xAxis).Norm()
	default: // "+y"
		yAxis = dir
		ref := math3d.Vec3{Z: 1}
		if math.Abs(float64(yAxis.Dot(ref))) > 0.999 {
			ref = math3d.Vec3{X: 1}
		}
		xAxis = yAxis.Cross(ref).Norm()
		zAxis = xAxis.Cross(yAxis).Norm()
	}
	m := math3d.Mat3FromCols(xAxis, yAxis, zAxis)
	return scenecore3.CanonicalQuat(math3d.QuatFromMat3(m))
}
