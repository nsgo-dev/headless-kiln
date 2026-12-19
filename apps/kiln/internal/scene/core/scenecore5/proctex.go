package scenecore5

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
)

// IsValidTextureSize reports whether n is a power of two from 64 to MaxTextureSize, one side of a synthesized texture.
func IsValidTextureSize(n int) bool {
	return n >= 64 && n <= scenecore3.MaxTextureSize && n&(n-1) == 0
}
