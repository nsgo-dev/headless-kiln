package meshfl

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/propkit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/propkit/timber"
)

// MeshfloorCommand lays wooden floors.
var MeshfloorCommand = propkit.Command(propkit.Spec{
	Kind:    "floor",
	Summary: "Generate a wooden floor of single boards with staggered ends, each of its own grain and tone, 18 mm thick",
	Styles:  timber.FloorStyles,
	Numbers: []propkit.Number{
		{Name: "width", Usage: "`length` along X in meters", Default: 4, Min: 0.3, Max: 40},
		{Name: "depth", Usage: "`length` along Z in meters", Default: 3, Min: 0.3, Max: 40},
		{Name: "board-width", Usage: "`width` of a board in meters, rounded so that the rows fill the floor", Default: 0.14, Min: 0.04, Max: 0.4},
		{Name: "board-length", Usage: "`length` of the longest boards in meters", Default: 1.5, Min: 0.3, Max: 2},
	},
	Colors:  []propkit.Color{{Name: "color", Usage: "`color` #rrggbb of the wood"}},
	Choices: []propkit.Choice{{Name: "along", Usage: "`axis` the boards run along", Values: []string{"x", "z"}}},
	Build:   timber.Floor,
})
