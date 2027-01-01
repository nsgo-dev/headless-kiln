package scenecore5

import "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"

// IsValidBakeSize reports whether size is a power of two between 64 and MaxTextureSize inclusive, one side of a baked square map.
func IsValidBakeSize(size int) bool {
	return IsValidTextureSize(size)
}

// IsValidBakeMapSize reports whether size is a power of two between 64 and MaxBakeSize inclusive, one side of a map kiln bakemaps writes.
func IsValidBakeMapSize(size int) bool {
	return size >= 64 && size <= scenecore3.MaxBakeSize && size&(size-1) == 0
}
