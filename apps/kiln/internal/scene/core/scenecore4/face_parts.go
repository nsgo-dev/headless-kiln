package scenecore4

import (
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore1"
)

// isFacePartsName reports whether name is one AddFaceParts gives its node.
func IsFacePartsName(name string) bool { return name == scenecore1.FacePartsName }
