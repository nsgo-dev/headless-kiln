package sceneuvabf

import "github.com/nsgo-dev/nsgo-game/pkg/scenemodel"

// SeamGroupWeights is each vertex's weight in the vertex group name of part p of drawable d, named as a vgroup seam source names it: color:r|g|b|a, a vertex attribute starting with an underscore, or a joint as joint:<name> or its bare name. It is nil when the part lacks the group. `kiln edgemark` selects vertex group boundaries with it, so both commands read groups alike.
func SeamGroupWeights(d *scenemodel.Drawable, p *scenemodel.Part, name string) []float64 {
	return seamGroupWeights(d, p, name)
}
