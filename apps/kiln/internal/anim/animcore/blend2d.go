package animcore

import (
	"cmp"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"math"
	"slices"
)

func SortGLBClipEvents(events []scenecore2.GLBClipEvent) {
	slices.SortStableFunc(events, func(a, b scenecore2.GLBClipEvent) int {
		if c := cmp.Compare(a.Time, b.Time); c != 0 {
			return c
		}
		return cmp.Compare(a.Name, b.Name)
	})
}

func HasNearbyClipEvent(events []scenecore2.GLBClipEvent, name string, t, tol float64) bool {
	for _, ev := range events {
		if ev.Name == name && math.Abs(float64(ev.Time)-t) <= tol {
			return true
		}
	}
	return false
}
