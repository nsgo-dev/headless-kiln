package authormeshdam

import "testing"

// TestMeshCrystalSmall grows small crystals about the large ones, which stay as they are without them, and keeps the model within 8000 triangles.
func TestMeshCrystalSmall(t *testing.T) {
	for _, style := range MeshCrystalStyles() {
		t.Run(style, func(t *testing.T) {
			opts := DefaultMeshCrystalOptions()
			opts.Style = style
			_, with, err := BuildMeshCrystalGLB(opts)
			if err != nil {
				t.Fatal(err)
			}
			opts.Small = false
			_, without, err := BuildMeshCrystalGLB(opts)
			if err != nil {
				t.Fatal(err)
			}
			grows := style != mcryStyleOre && style != mcryStyleFloating
			if without.Small != 0 || grows != (with.Small > 0) {
				t.Errorf("%d small crystals with them and %d without", with.Small, without.Small)
			}
			if grows && (with.Small < 50 || with.Triangles > 8000) {
				t.Errorf("%d small crystals, %d triangles in all", with.Small, with.Triangles)
			}
			if with.BoundsMin[1] != without.BoundsMin[1] || with.BoundsMax[1] != without.BoundsMax[1] {
				t.Errorf("the small crystals change the height from %v, %v to %v, %v", without.BoundsMin, without.BoundsMax, with.BoundsMin, with.BoundsMax)
			}
			opts.Small, opts.Base = true, false
			if _, bare, err := BuildMeshCrystalGLB(opts); err != nil || bare.Small != 0 {
				t.Errorf("%d small crystals on no base, %v", bare.Small, err)
			}
		})
	}
}
