package meshte

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/propkit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/propkit/teaware"
)

// MeshteapotCommand makes teapots and kettles.
var MeshteapotCommand = propkit.Command(propkit.Spec{
	Kind:    "teapot",
	Summary: "Generate a teapot with a lid, a hollow spout and a handle in porcelain, stoneware, cast iron or enamel",
	Styles:  teaware.TeapotStyles,
	Colors:  []propkit.Color{{Name: "glaze-color", Usage: "`color` #rrggbb of the glaze, iron or enamel"}},
	Build:   teaware.Teapot,
})
