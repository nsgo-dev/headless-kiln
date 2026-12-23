package blendgeo

import (
	"strings"
	"testing"
)

// TestImageNodes holds the colours Image Texture samples to 5e-5, since Blender's sRGB decoding is up to 2e-5 from the exact curve kiln uses.
func TestImageNodes(t *testing.T) {
	checkFixture(t, "images/image_b52", func(_, attr string) float64 {
		if strings.HasSuffix(attr, "_c") {
			return 5e-5
		}
		return floatTol
	})
}
