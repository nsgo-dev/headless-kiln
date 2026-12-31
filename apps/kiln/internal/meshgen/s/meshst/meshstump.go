package meshst

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/propkit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/propkit/timber"
)

// MeshstumpCommand makes tree stumps.
var MeshstumpCommand = propkit.Command(propkit.Spec{
	Kind:    "stump",
	Summary: "Generate a tree stump with roots, bark and rings: cut, mossy, a chopping block or broken",
	Styles:  timber.StumpStyles,
	Numbers: []propkit.Number{
		{Name: "height", Usage: "`height` in meters (0 uses the style's own)", Min: 0.1, Max: 2},
		{Name: "radius", Usage: "`radius` in meters above the roots (0 uses the style's own)", Min: 0.06, Max: 1},
	},
	Choices: []propkit.Choice{{Name: "wood", Usage: "`tree` it comes from", Values: timber.Barks}},
	Colors:  []propkit.Color{{Name: "moss-color", Usage: "`color` #rrggbb of the moss of a mossy stump"}},
	Build:   timber.Stump,
})
