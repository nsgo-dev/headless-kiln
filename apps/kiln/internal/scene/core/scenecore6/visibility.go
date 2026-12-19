package scenecore6

import (
	"fmt"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// ApplyVisibility filters b.Drawables (and updates node visibility for hidden subtrees) according to -isolate and -hide object ID lists, returning a restore function that puts b back as it was.
// Lights and cameras are never hidden by -isolate so lighting and framing remain intact.
func ApplyVisibility(b *scenemodel.Built, isolateIDs, hideIDs []string) (func(), error) {
	if b == nil || (len(isolateIDs) == 0 && len(hideIDs) == 0) {
		return func() {}, nil
	}
	isoNodes := make([]*scene3d.Node, 0, len(isolateIDs))
	for _, id := range isolateIDs {
		n := b.Objects[id]
		if n == nil {
			return nil, fmt.Errorf("-isolate: unknown object id %q", id)
		}
		isoNodes = append(isoNodes, n)
	}
	hideNodes := make([]*scene3d.Node, 0, len(hideIDs))
	for _, id := range hideIDs {
		n := b.Objects[id]
		if n == nil {
			return nil, fmt.Errorf("-hide: unknown object id %q", id)
		}
		hideNodes = append(hideNodes, n)
	}

	origDrawables := b.Drawables
	type savedVis struct {
		node *scene3d.Node
		vis  bool
	}
	var saved []savedVis

	matchesAny := func(n *scene3d.Node, roots []*scene3d.Node) bool {
		for _, r := range roots {
			if scenecore4.IsDescendantOrSelf(n, r) {
				return true
			}
		}
		return false
	}

	kept := make([]*scenemodel.Drawable, 0, len(origDrawables))
	for _, d := range origDrawables {
		if d == nil || d.Node == nil {
			continue
		}
		if len(isoNodes) > 0 && !matchesAny(d.Node, isoNodes) {
			continue
		}
		if len(hideNodes) > 0 && matchesAny(d.Node, hideNodes) {
			continue
		}
		kept = append(kept, d)
	}
	b.Drawables = kept

	// Also mark hidden subtree roots invisible so scene3d.Pick / collider queries skip them.
	for _, hn := range hideNodes {
		if len(isoNodes) == 0 || !scenecore5.IsAncestorOfAny(hn, isoNodes) {
			saved = append(saved, savedVis{node: hn, vis: hn.Visible})
			hn.Visible = false
		}
	}

	return func() {
		b.Drawables = origDrawables
		for _, sv := range saved {
			sv.node.Visible = sv.vis
		}
	}, nil
}
