package blendgen

import "testing"

// TestMultiresMatchesBlender holds the Multiresolution modifier to the meshes Blender evaluates from sculpted displacement, at and below the sculpted level and with each of its settings, as matchSubdivided compares them.
func TestMultiresMatchesBlender(t *testing.T) {
	matchSubdivided(t, "testdata/multires_b52", 1e-4, 3e-3)
}
