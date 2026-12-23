package blendgeo

import "testing"

// TestFillCurve holds Fill Curve to Blender: the same points, faces and edges, matched to Blender's by position as for Convex Hull, since kiln orders the faces and their first corners its own way and Blender as its triangulator finds them.
func TestFillCurve(t *testing.T) {
	geomAlign = true
	t.Cleanup(func() { geomAlign = false })
	checkGeometryFixture(t, "curve/fill_b52")
}
