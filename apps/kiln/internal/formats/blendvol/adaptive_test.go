package blendvol

import (
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// TestAdaptiveSurfaceMergesFlatLeaves holds AdaptiveSurface to a flat floor at z = 4.3 in a box of 16 voxels: each leaf holding only floor cells makes one vertex at their mean, the walls, at right angles to the floor, keep their cells apart from it below Adaptivity 1, and Adaptivity 0 is Surface.
func TestAdaptiveSurfaceMergesFlatLeaves(t *testing.T) {
	g := &Grid{VoxelSize: 1, Size: [3]int{16, 16, 16}, Outside: -1}
	g.Values = make([]float32, 16*16*16)
	for k := range 16 {
		for n := range 16 * 16 {
			g.Values[k*256+n] = float32(4.3 - float64(k))
		}
	}
	flat := g.Surface(0, blend.Identity())
	if same := g.AdaptiveSurface(0, 0, blend.Identity()); len(same.Positions) != len(flat.Positions) || len(same.CornerVerts) != len(flat.CornerVerts) {
		t.Fatalf("Adaptivity 0 gives %d vertices and %d corners, want Surface's %d and %d", len(same.Positions), len(same.CornerVerts), len(flat.Positions), len(flat.CornerVerts))
	}
	m := g.AdaptiveSurface(0, 0.5, blend.Identity())
	if len(m.Positions) >= len(flat.Positions) {
		t.Fatalf("%d vertices, want fewer than Surface's %d", len(m.Positions), len(flat.Positions))
	}
	found := false
	for _, p := range m.Positions {
		found = found || math.Abs(float64(p[0])-4) < 1e-5 && math.Abs(float64(p[1])-4) < 1e-5 && math.Abs(float64(p[2])-4.3) < 1e-5
	}
	if !found {
		t.Error("no vertex at the mean of the floor cells of the leaf at the origin, (4, 4, 4.3)")
	}
	for f := range m.Faces() {
		if a, b := m.Face(f); b-a < 3 || b-a > 4 {
			t.Fatalf("face %d has %d corners", f, b-a)
		}
	}
	if whole := g.AdaptiveSurface(0, 1, blend.Identity()); len(whole.Positions) > len(m.Positions) {
		t.Errorf("Adaptivity 1 gives %d vertices, more than 0.5's %d", len(whole.Positions), len(m.Positions))
	}
}
