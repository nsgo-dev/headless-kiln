package authorbuild

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenelay"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

// layerPlace is where a vertex lies on a shell of its own that a `shape: layer` lays over other things, such as moss over stones.
type layerPlace uint8

const (
	// notLaid is on no such layer, laidOver on the face of one and laidUnder on the side it lies with, which nobody sees.
	notLaid layerPlace = iota
	laidOver
	laidUnder
)

// layerAt is where the vertex at q, of the shell tag, lies on the layer that makes most of it; w are the shares of prims there.
func layerAt(tag int32, prims []scenesculpt.CompiledPrim, keep []int32, w []float64, q [3]float64) layerPlace {
	if tag == 0 {
		return notLaid
	}
	for _, i := range keep {
		if c, ok := prims[i].Lay.(*scenelay.Coat); ok && w[i] > 0.5 {
			if c.Rise(q) < 0 {
				return laidUnder
			}
			return laidOver
		}
	}
	return notLaid
}
