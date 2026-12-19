package sceneproctex

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
)

// Strip returns the strip of a trim sheet named name.
func (r *ProcTexResult) Strip(name string) (scenecore3.TrimStrip, bool) {
	for _, s := range r.Strips {
		if s.Name == name {
			return s, true
		}
	}
	return scenecore3.TrimStrip{}, false
}
