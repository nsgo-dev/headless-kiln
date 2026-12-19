package scenecore5

import (
	"cmp"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
)

func SortJointWeights(entries []scenecore3.JointWeight) {
	slices.SortFunc(entries, func(a, b scenecore3.JointWeight) int {
		if a.Weight > b.Weight {
			return -1
		}
		if a.Weight < b.Weight {
			return 1
		}
		return cmp.Compare(a.Joint, b.Joint)
	})
}
