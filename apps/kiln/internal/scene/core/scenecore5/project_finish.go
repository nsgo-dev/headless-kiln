package scenecore5

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
)

// nearestLab is the index of the centre of cs nearest s, the first on a tie.
func NearestLab(cs [][3]float64, s [3]float64) int {
	bi, bd := 0, math.Inf(1)
	for i, c := range cs {
		d := scenecore3.Sub3(c, s)
		if dd := scenecore3.Dot3(d, d); dd < bd {
			bi, bd = i, dd
		}
	}
	return bi
}
