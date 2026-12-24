package furshell

import (
	"math"

	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

// FurDoc maps o's grooming over a surface of area square metres onto NSGo Game's strand fur, with rootColor and tipColor as sRGB "#rrggbb". It returns the strand count the density asks for, which the doc clamps to sceneformat.MaxFurCount.
//
// Comb is the doc's comb in object space, whose part along the surface leans each strand as the shells' tips lean, and Gravity becomes Droop, which bends toward the object's local -Y as the shells, built in the surface's space, do. The Surface masks are left to the caller: FurDoc's own read an image from the project root or a linear vertex channel, where kiln's read an image's luminance or a vertex channel as sRGB.
func FurDoc(o Options, area float64, rootColor, tipColor string) (sceneformat.FurDoc, int) {
	want := int(math.Round(o.Density * 1e4 * area))
	return sceneformat.FurDoc{
		Count:           min(max(want, 1), sceneformat.MaxFurCount),
		Seed:            uint64(o.Seed),
		Length:          float32(o.Length),
		LengthVariation: float32(o.LengthVariation),
		RootWidth:       float32(o.RootWidth()),
		TipWidth:        float32(o.TipWidth),
		RootColor:       rootColor,
		TipColor:        tipColor,
		Droop:           float32(o.Gravity),
		Comb:            sceneformat.FurComb{float32(o.Comb[0]), float32(o.Comb[1]), float32(o.Comb[2])},
	}, want
}
