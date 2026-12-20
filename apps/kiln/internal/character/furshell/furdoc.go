package furshell

import (
	"math"

	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

// FurDoc maps o's grooming over a surface of area square metres onto NSGo Game's strand fur, with rootColor and tipColor as sRGB "#rrggbb". It returns the strand count the density asks for, which the doc clamps to sceneformat.MaxFurCount.
//
// FurDoc has no comb direction and no density or length masks (nsgo-game pkg/sceneformat/format.go FurDoc), so Comb and the Surface masks have no counterpart: kiln fur warns fur-unmapped for them, and Gravity becomes Droop, which bends toward the object's local -Y rather than world -Y. https://github.com/nsgo-dev/nsgo-game/issues/4174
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
	}, want
}
