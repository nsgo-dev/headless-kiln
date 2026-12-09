package scene

import (
	"fmt"

	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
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
			if isDescendantOrSelf(n, r) {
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
		if len(isoNodes) == 0 || !isAncestorOfAny(hn, isoNodes) {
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

func isAncestorOfAny(candidate *scene3d.Node, nodes []*scene3d.Node) bool {
	for _, n := range nodes {
		if isDescendantOrSelf(n, candidate) {
			return true
		}
	}
	return false
}

// SetActiveCameraPtr temporarily marks target as the only current camera in b.Cameras and returns a restore closure.
func SetActiveCameraPtr(b *scenemodel.Built, target *scenemodel.Camera) func() {
	if b == nil || target == nil {
		return func() {}
	}
	prev := make([]bool, len(b.Cameras))
	for i, c := range b.Cameras {
		if c != nil {
			prev[i] = c.Doc.Current
			c.Doc.Current = (c == target)
		}
	}
	return func() {
		for i, c := range b.Cameras {
			if c != nil {
				c.Doc.Current = prev[i]
			}
		}
	}
}

// SetActiveCamera temporarily selects the camera with objectID as the active camera in b.Cameras, returning a restore closure and whether a match was found.
func SetActiveCamera(b *scenemodel.Built, objectID string) (func(), bool) {
	if b == nil || objectID == "" {
		return func() {}, false
	}
	for _, c := range b.Cameras {
		if c != nil && c.Object == objectID {
			return SetActiveCameraPtr(b, c), true
		}
	}
	return func() {}, false
}

// CameraIDs returns the IDs of b's cameras in b.Cameras order: a scene camera's object ID, and for a camera on a glTF node of a model the "<object>/<name>" or "<object>/#<index>" ID NSGo Game gives it (scenemodel.Camera.Object). These are the IDs SetActiveCamera and -camera take.
func CameraIDs(b *scenemodel.Built) []string {
	if b == nil {
		return nil
	}
	out := make([]string, 0, len(b.Cameras))
	for _, c := range b.Cameras {
		if c != nil && c.Object != "" {
			out = append(out, c.Object)
		}
	}
	return out
}

// IsolateCameras drops from b.Cameras every camera outside the objects ids and their descendants, which ApplyVisibility keeps for framing, so an export of a selection carries only the cameras inside it. It returns a function that restores b.Cameras.
func IsolateCameras(b *scenemodel.Built, ids []string) func() {
	if b == nil || len(ids) == 0 {
		return func() {}
	}
	orig := b.Cameras
	var kept []*scenemodel.Camera
	for _, c := range orig {
		if c == nil || c.Node == nil {
			continue
		}
		for _, id := range ids {
			if n := b.Objects[id]; n != nil && isDescendantOrSelf(c.Node, n) {
				kept = append(kept, c)
				break
			}
		}
	}
	b.Cameras = kept
	return func() { b.Cameras = orig }
}

// WithinObjects reports whether object id is one of ids or a descendant of one; every id is within an empty ids.
func WithinObjects(b *scenemodel.Built, id string, ids []string) bool {
	if len(ids) == 0 {
		return true
	}
	n := b.Objects[id]
	for _, root := range ids {
		if r := b.Objects[root]; n != nil && r != nil && isDescendantOrSelf(n, r) {
			return true
		}
	}
	return false
}
