package meshru

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/propkit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/propkit/textile"
)

// MeshrugCommand makes rugs and carpets.
var MeshrugCommand = propkit.Command(propkit.Spec{
	Kind:    "rug",
	Summary: "Generate a woven rug or carpet that lies like cloth, with its pattern, pile and fringe",
	Styles:  textile.Styles, StyleNote: "; braided is round or oval, kazak has bold medallions in a broad border",
	Numbers: []propkit.Number{
		{Name: "width", Usage: "`length` along X in meters (0 uses the style's own)", Min: 0.4, Max: 8},
		{Name: "depth", Usage: "`length` along Z in meters (0 uses the style's own)", Min: 0.4, Max: 8},
	},
	Colors: []propkit.Color{
		{Name: "color", Usage: "main `color` #rrggbb"},
		{Name: "border-color", Usage: "`color` #rrggbb of the border or second yarn"},
		{Name: "accent-color", Usage: "`color` #rrggbb of the medallions of a kazak"},
		{Name: "fringe-color", Usage: "`color` #rrggbb of the fringe"},
	},
	Build: textile.Rug,
})
