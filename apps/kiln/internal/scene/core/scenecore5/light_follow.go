package scenecore5

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// HasCharacterParts reports whether the drawables under the object root (every drawable when root is "") include a skinned or toon-shaded part: the models kiln turntable lights from the camera by default, since a character is judged from every side by the same key light and toon bands put whatever faces away from a fixed light in the darkest band.
func HasCharacterParts(b *scenemodel.Built, root string) bool {
	if b == nil {
		return false
	}
	var rootNode *scene3d.Node
	if root != "" {
		if rootNode = b.Objects[root]; rootNode == nil {
			return false
		}
	}
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
			continue
		}
		if rootNode != nil && !scenecore4.IsDescendantOrSelf(d.Node, rootNode) {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if scenecore2.PartSkinned(d, p) || p.Material.Shading == scenemodel.MaterialToon {
				return true
			}
		}
	}
	return false
}
