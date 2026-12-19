package scenecore4

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
)

// quatMat3 converts quaternion (w, x, y, z) to a rotation matrix, normalising it first.
func QuatMat3(q [4]float64) [3][3]float64 {
	l := math.Sqrt(q[0]*q[0] + q[1]*q[1] + q[2]*q[2] + q[3]*q[3])
	if l < 1e-30 {
		return scenecore3.Identity3
	}
	w, x, y, z := q[0]/l, q[1]/l, q[2]/l, q[3]/l
	return [3][3]float64{
		{1 - 2*(y*y+z*z), 2 * (x*y - w*z), 2 * (x*z + w*y)},
		{2 * (x*y + w*z), 1 - 2*(x*x+z*z), 2 * (y*z - w*x)},
		{2 * (x*z - w*y), 2 * (y*z + w*x), 1 - 2*(x*x+y*y)},
	}
}
