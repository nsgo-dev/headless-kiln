package scenecore6

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
)

// isBodyMaterial reports whether name is the template body's material, or its hands' on a model that keeps its surface.
func IsBodyMaterial(name string) bool {
	return name == scenecore5.BodySkinMaterial || name == scenecore5.HandsMaterial
}
