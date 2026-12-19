package scenecore7

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// packInfluences keeps the top min(limit, 4) influences, normalizes them so the float32 weights sum strictly to 1.0, and returns the packed 4-slot joint/weight arrays plus the number of nonzero influences.
// If entries has no positive weight, it binds wholly to fallbackJoint with weight 1.0.
func PackInfluences(entries []scenecore3.JointWeight, limit int, fallbackJoint uint16) ([4]uint16, math3d.Vec4, int) {
	if limit <= 0 || limit > 4 {
		limit = 4
	}
	merged := scenecore6.MergeJointWeights(entries)
	if len(merged) == 0 {
		return [4]uint16{fallbackJoint, 0, 0, 0}, math3d.Vec4{X: 1}, 1
	}
	if len(merged) > limit {
		merged = merged[:limit]
	}
	sum := 0.0
	for _, e := range merged {
		sum += e.Weight
	}
	if sum <= 0 || math.IsNaN(sum) || math.IsInf(sum, 0) {
		return [4]uint16{fallbackJoint, 0, 0, 0}, math3d.Vec4{X: 1}, 1
	}
	var j4 [4]uint16
	var w4 [4]float32
	n := 0
	var sum32 float32
	for _, e := range merged {
		wf := float32(e.Weight / sum)
		if wf <= 0 {
			continue
		}
		j4[n] = e.Joint
		w4[n] = wf
		sum32 += wf
		n++
	}
	if n == 0 {
		return [4]uint16{fallbackJoint, 0, 0, 0}, math3d.Vec4{X: 1}, 1
	}
	// Adjust the dominant slot so the float32 sum is strictly 1.0.
	if diff := float32(1) - sum32; diff != 0 {
		w4[0] += diff
	}
	return j4, math3d.Vec4{X: w4[0], Y: w4[1], Z: w4[2], W: w4[3]}, n
}
