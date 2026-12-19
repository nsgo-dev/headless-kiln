package animcore

import (
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func AtrmAnimDuration(a gltf.Animation) float64 {
	var dur float64
	for _, ch := range a.Channels {
		for _, t := range ch.Times {
			if float64(t) > dur {
				dur = float64(t)
			}
		}
	}
	return dur
}
