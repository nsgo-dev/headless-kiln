package animcore

import (
	"cmp"
	"math"
	"slices"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene"
)

func SortGLBClipEvents(events []scene.GLBClipEvent) {
	slices.SortStableFunc(events, func(a, b scene.GLBClipEvent) int {
		if c := cmp.Compare(a.Time, b.Time); c != 0 {
			return c
		}
		return cmp.Compare(a.Name, b.Name)
	})
}

func HasNearbyClipEvent(events []scene.GLBClipEvent, name string, t, tol float64) bool {
	for _, ev := range events {
		if ev.Name == name && math.Abs(float64(ev.Time)-t) <= tol {
			return true
		}
	}
	return false
}
