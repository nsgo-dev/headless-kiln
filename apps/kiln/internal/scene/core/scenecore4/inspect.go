package scenecore4

import (
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore2"
)

// Box is an axis-aligned box in world space.
type Box struct {
	Min scenecore2.Vec `json:"min"`
	Max scenecore2.Vec `json:"max"`
}
