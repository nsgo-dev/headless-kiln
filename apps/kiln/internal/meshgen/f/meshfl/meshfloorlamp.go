package meshfl

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/propkit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/propkit/lamps"
)

// MeshfloorlampCommand makes floor lamps.
var MeshfloorlampCommand = propkit.Command(propkit.Spec{
	Kind:     "floorlamp",
	Summary:  "Generate a floor lamp with its shade, bulb, joints and cable, lit or off",
	Styles:   lamps.Styles,
	Numbers:  []propkit.Number{{Name: "height", Usage: "`height` in meters (0 uses the style's own)", Min: 0.8, Max: 3}},
	Switches: []propkit.Switch{{Name: "off", Usage: "leave the bulb dark"}},
	Colors: []propkit.Color{
		{Name: "shade-color", Usage: "`color` #rrggbb of the shade"},
		{Name: "metal-color", Usage: "`color` #rrggbb of the metal"},
		{Name: "wood-color", Usage: "`color` #rrggbb of the wood"},
	},
	Build: lamps.Floor,
})
