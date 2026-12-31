package meshlo

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/propkit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/propkit/timber"
)

// MeshlogCommand makes logs and firewood.
var MeshlogCommand = propkit.Command(propkit.Spec{
	Kind:    "log",
	Summary: "Generate a log with bark and growth rings: sawn, fallen, a bench, split firewood or a pile",
	Styles:  timber.LogStyles,
	Numbers: []propkit.Number{
		{Name: "length", Usage: "`length` in meters (0 uses the style's own)", Min: 0.15, Max: 8},
		{Name: "radius", Usage: "`radius` in meters (0 uses the style's own)", Min: 0.02, Max: 0.8},
	},
	Choices: []propkit.Choice{{Name: "wood", Usage: "`tree` it comes from", Values: timber.Barks}},
	Colors:  []propkit.Color{{Name: "moss-color", Usage: "`color` #rrggbb of the moss of a fallen log"}},
	Build:   timber.Log,
})
