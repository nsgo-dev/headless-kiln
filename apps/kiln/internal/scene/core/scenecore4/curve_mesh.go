package scenecore4

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
)

func EvalCentripetalCatmullRom(p0, p1, p2, p3 [3]float64, u float64) [3]float64 {
	const minDT = 1e-6
	t0 := 0.0
	t1 := t0 + max(math.Sqrt(scenecore1.CVecDist(p0, p1)), minDT)
	t2 := t1 + max(math.Sqrt(scenecore1.CVecDist(p1, p2)), minDT)
	t3 := t2 + max(math.Sqrt(scenecore1.CVecDist(p2, p3)), minDT)

	t := t1 + u*(t2-t1)
	a1 := scenecore1.CVecLerp(p0, p1, (t-t0)/(t1-t0))
	a2 := scenecore1.CVecLerp(p1, p2, (t-t1)/(t2-t1))
	a3 := scenecore1.CVecLerp(p2, p3, (t-t2)/(t3-t2))
	b1 := scenecore1.CVecLerp(a1, a2, (t-t0)/(t2-t0))
	b2 := scenecore1.CVecLerp(a2, a3, (t-t1)/(t3-t1))
	return scenecore1.CVecLerp(b1, b2, (t-t1)/(t2-t1))
}
