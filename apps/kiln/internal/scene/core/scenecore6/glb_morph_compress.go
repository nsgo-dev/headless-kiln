package scenecore6

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
)

// MorphCompressReport summarizes CompressMorphTargetsGLB.
type MorphCompressReport struct {
	Targets []scenecore4.MorphTargetCompression `json:"targets"`
	// Skipped lists the target accessors left as they were, as "mesh/target/SEMANTIC: reason".
	Skipped     []string `json:"skipped,omitempty"`
	BytesBefore int      `json:"bytesBefore"`
	BytesAfter  int      `json:"bytesAfter"`
}

// mcQuantizeError is the longest rounding error of the kept deltas stored as component type ct, or ok false when a component is outside its range.
func McQuantizeError(vals []float64, kept []int, ct int) (float64, bool) {
	worst := 0.0
	for _, v := range kept {
		s := 0.0
		for c := range 3 {
			x := vals[3*v+c]
			if ct != scenecore2.QzFloat && math.Abs(x) > 1 {
				return 0, false
			}
			d := scenecore4.McDequant(scenecore4.McEncode(x, ct), ct) - x
			s += d * d
		}
		worst = max(worst, math.Sqrt(s))
	}
	return worst, true
}
