package scenecore5

import (
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func IsAncestorOfAny(candidate *scene3d.Node, nodes []*scene3d.Node) bool {
	for _, n := range nodes {
		if scenecore4.IsDescendantOrSelf(n, candidate) {
			return true
		}
	}
	return false
}

// SetActiveCamera temporarily selects the camera with objectID as the active camera in b.Cameras, returning a restore closure and whether a match was found.
func SetActiveCamera(b *scenemodel.Built, objectID string) (func(), bool) {
	if b == nil || objectID == "" {
		return func() {}, false
	}
	for _, c := range b.Cameras {
		if c != nil && c.Object == objectID {
			return scenecore4.SetActiveCameraPtr(b, c), true
		}
	}
	return func() {}, false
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
			if n := b.Objects[id]; n != nil && scenecore4.IsDescendantOrSelf(c.Node, n) {
				kept = append(kept, c)
				break
			}
		}
	}
	b.Cameras = kept
	return func() { b.Cameras = orig }
}

// IsolateLights is IsolateCameras for b.Lights.
func IsolateLights(b *scenemodel.Built, ids []string) func() {
	if b == nil || len(ids) == 0 {
		return func() {}
	}
	orig := b.Lights
	var kept []*scenemodel.Light
	for _, l := range orig {
		if l == nil || l.Node == nil {
			continue
		}
		if slices.ContainsFunc(ids, func(id string) bool {
			n := b.Objects[id]
			return n != nil && scenecore4.IsDescendantOrSelf(l.Node, n)
		}) {
			kept = append(kept, l)
		}
	}
	b.Lights = kept
	return func() { b.Lights = orig }
}

// WithinObjects reports whether object id is one of ids or a descendant of one; every id is within an empty ids.
func WithinObjects(b *scenemodel.Built, id string, ids []string) bool {
	if len(ids) == 0 {
		return true
	}
	n := b.Objects[id]
	for _, root := range ids {
		if r := b.Objects[root]; n != nil && r != nil && scenecore4.IsDescendantOrSelf(n, r) {
			return true
		}
	}
	return false
}
