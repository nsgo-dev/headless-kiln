package scenetoyshop

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneproctex"
)

// The built-in presets are layer stacks like any *.texture.yaml. The six from before the stack (brushed-metal through stone) keep their exact fields, seeds and period floors, so their maps are unchanged.

func Tp(u, v int) *scenecore3.TexPair { return &scenecore3.TexPair{u, v} }

func Tf(v float64) *float64 { return &v }

func Ts(v int64) *int64 { return &v }

// stops scales the linear colour c by each factor, as the original presets shaded their base colour.
func Stops(c [3]float64, factors ...float64) [][3]float64 {
	out := make([][3]float64, len(factors))
	for i, f := range factors {
		out[i] = sceneproctex.ScaleRGB(c, f)
	}
	return out
}
