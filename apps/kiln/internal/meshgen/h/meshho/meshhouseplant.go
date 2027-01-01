package meshho

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/propkit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/propkit/greenery"
)

// MeshhouseplantCommand makes potted plants for rooms.
var MeshhouseplantCommand = propkit.Command(propkit.Spec{
	Kind:    "houseplant",
	Summary: "Generate a potted house plant for a room, its leaves bent by their weight and painted with their veins (monstera, rubber fig, snake plant, spider plant)",
	Styles:  greenery.Styles, StyleNote: "; the first three stand on the floor, spider on a shelf",
	Numbers: []propkit.Number{
		{Name: "height", Usage: "`height` with the pot in meters, about (0 uses the style's own)", Min: 0.15, Max: 3},
		{Name: "pot-width", Usage: "`width` of the pot in meters (0 suits the height)", Min: 0.05, Max: 1},
	},
	Colors: []propkit.Color{
		{Name: "leaf-color", Usage: "`color` #rrggbb of the leaves"},
		{Name: "pot-color", Usage: "`color` #rrggbb of the pot"},
	},
	Build: greenery.Plant,
})
