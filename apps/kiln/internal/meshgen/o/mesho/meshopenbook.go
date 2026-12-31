package mesho

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/propkit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/propkit/paper"
)

// MeshopenbookCommand makes books that lie open.
var MeshopenbookCommand = propkit.Command(propkit.Spec{
	Kind:    "openbook",
	Summary: "Generate a book lying open with printed, painted or handwritten pages, loose leaves and a ribbon",
	Styles:  paper.Styles,
	Numbers: []propkit.Number{{Name: "depth", Usage: "`height` of a page in meters, along Z (0 uses the style's own)", Min: 0.05, Max: 1}},
	Switches: []propkit.Switch{
		{Name: "flat", Usage: "let every leaf lie flat"},
		{Name: "no-ribbon", Usage: "leave the ribbon out"},
	},
	Colors: []propkit.Color{
		{Name: "cover-color", Usage: "`color` #rrggbb of the cover"},
		{Name: "paper-color", Usage: "`color` #rrggbb of the paper"},
		{Name: "ribbon-color", Usage: "`color` #rrggbb of the ribbon"},
		{Name: "ink-color", Usage: "`color` #rrggbb of the journal's handwriting"},
	},
	Build: paper.OpenBook,
})
