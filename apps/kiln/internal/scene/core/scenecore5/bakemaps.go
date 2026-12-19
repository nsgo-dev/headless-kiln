package scenecore5

// IsValidBakeSize reports whether size is a power of two between 64 and MaxTextureSize inclusive, one side of a baked square map.
func IsValidBakeSize(size int) bool {
	return IsValidTextureSize(size)
}
