package scenescatter

import (
	"testing"
)

func TestScatterPointsMinSlope(t *testing.T) {
	verts, tris := flatPlaneMesh(10)
	pts, _, err := ScatterPoints(verts, tris, ScatterOptions{Count: 10, MinSlopeDeg: 5, Seed: 1})
	if err != nil {
		t.Fatal(err)
	}
	if len(pts) != 0 {
		t.Fatalf("min slope 5 placed %d points on a flat plane", len(pts))
	}
}
