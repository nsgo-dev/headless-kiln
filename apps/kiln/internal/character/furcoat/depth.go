package furcoat

import (
	"image"
	"image/color"
	"math"

	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// depthSteps is how many heights the occlusion map of a coat tells apart, and depthPales how many shades of hair, from black to white.
const depthSteps, depthPales = 64, 32

// sky is the share of the light from all round that reaches a strand at height h, from the root at 0 to the tip at 1, past the strands beside it, before any of it comes back off them. It was fitted to how bright coats are, short and long, lying and standing, where every strand stops traced light. It falls fastest just under the tips and slowly below: with much darker roots each tuft stands out like a scale.
func sky(h float64) float64 { return 1 - 0.55*math.Sqrt(1-h) }

// comesBack is the share of what strands throw back that lights others; the rest leaves the coat.
const comesBack = 0.9

// depthMap is the occlusion map of a coat. A renderer lights every shell by the whole sky, however deep it lies, and so does a path tracer that lets light in through the backs of single-sided surfaces, as kiln's does; that makes fur brighter than it is and hides its strands. The map runs from the roots at V 0 to the tips at V 1 and from black hair at U 0 to white at U 1, which passes nearly all light on to its neighbours; the shells' second UVs hold both.
func depthMap() *scenemodel.Texture {
	img := image.NewGray(image.Rect(0, 0, depthPales, depthSteps))
	for y := range depthSteps {
		for x := range depthPales {
			img.SetGray(x, y, color.Gray{Y: uint8(math.Round(255 * lit(sky((float64(y)+0.5)/depthSteps), comesBack*(float64(x)+0.5)/depthPales)))})
		}
	}
	return &scenemodel.Texture{Name: PartName + "_depth", Image: img, Sampler: render3d.SamplerLinearClamp()}
}

// luminance is how bright the linear colour c looks.
func luminance(c [3]float64) float64 { return 0.2126*c[0] + 0.7152*c[1] + 0.0722*c[2] }
