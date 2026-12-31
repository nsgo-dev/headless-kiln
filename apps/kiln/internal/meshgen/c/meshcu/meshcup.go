package meshcu

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/propkit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/propkit/teaware"
)

// MeshcupCommand makes cups and mugs.
var MeshcupCommand = propkit.Command(propkit.Spec{
	Kind:    "cup",
	Summary: "Generate a teacup, mug or glass, filled or empty, that matches a teapot of the same style and seed",
	Styles:  teaware.CupStyles, StyleNote: "; porcelain stands on a saucer",
	Numbers:  []propkit.Number{{Name: "fill", Usage: "how `full` it is, from 0 to 1", Default: 0.8, Min: 0, Max: 1}},
	Switches: []propkit.Switch{{Name: "no-saucer", Usage: "leave the porcelain cup's saucer out"}},
	Colors: []propkit.Color{
		{Name: "glaze-color", Usage: "`color` #rrggbb of the glaze, enamel or glass"},
		{Name: "clay-color", Usage: "`color` #rrggbb of the bare clay of stoneware"},
		{Name: "drink-color", Usage: "`color` #rrggbb of the drink"},
	},
	Build: teaware.Cup,
})
