package scenecore6

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// unpackInfluences extracts positive finite influences from a vertex's 4-slot skin entry, merging duplicates and sorting deterministically by weight descending then joint ascending.
func UnpackInfluences(j4 [4]uint16, w4 math3d.Vec4) []scenecore3.JointWeight {
	ws := [4]float64{float64(w4.X), float64(w4.Y), float64(w4.Z), float64(w4.W)}
	out := make([]scenecore3.JointWeight, 0, 4)
	for k := range 4 {
		w := ws[k]
		if math.IsNaN(w) || math.IsInf(w, 0) || w <= 0 {
			continue
		}
		j := j4[k]
		merged := false
		for i := range out {
			if out[i].Joint == j {
				out[i].Weight += w
				merged = true
				break
			}
		}
		if !merged {
			out = append(out, scenecore3.JointWeight{Joint: j, Weight: w})
		}
	}
	scenecore5.SortJointWeights(out)
	return out
}

// mergeJointWeights merges duplicate joint entries, drops non-positive/non-finite weights, and sorts deterministically.
func MergeJointWeights(entries []scenecore3.JointWeight) []scenecore3.JointWeight {
	out := make([]scenecore3.JointWeight, 0, len(entries))
	for _, e := range entries {
		if math.IsNaN(e.Weight) || math.IsInf(e.Weight, 0) || e.Weight <= 0 {
			continue
		}
		merged := false
		for i := range out {
			if out[i].Joint == e.Joint {
				out[i].Weight += e.Weight
				merged = true
				break
			}
		}
		if !merged {
			out = append(out, e)
		}
	}
	scenecore5.SortJointWeights(out)
	return out
}
