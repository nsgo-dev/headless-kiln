package scenecore4

import (
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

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
