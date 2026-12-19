package scenewaterbody

import (
	"testing"
)

func TestRoadParsePointsFlag(t *testing.T) {
	pts2D, err := ParseRoadPointsFlag("-10,-5; 0,2.5; 10,8")
	if err != nil {
		t.Fatalf("ParseRoadPointsFlag 2D: %v", err)
	}
	if len(pts2D) != 3 {
		t.Fatalf("got %d points, want 3", len(pts2D))
	}
	if pts2D[0] != [3]float64{-10, 0, -5} || pts2D[1] != [3]float64{0, 0, 2.5} || pts2D[2] != [3]float64{10, 0, 8} {
		t.Fatalf("unexpected 2D points: %v", pts2D)
	}

	pts3D, err := ParseRoadPointsFlag("0,1,0; 5,2.5,5; 10,1.5,12")
	if err != nil {
		t.Fatalf("ParseRoadPointsFlag 3D: %v", err)
	}
	if len(pts3D) != 3 || pts3D[1] != [3]float64{5, 2.5, 5} {
		t.Fatalf("unexpected 3D points: %v", pts3D)
	}

	for _, bad := range []string{"", "1,2", "1,2,3,4;5,6,7", "a,b;1,2"} {
		if _, err := ParseRoadPointsFlag(bad); err == nil {
			t.Errorf("ParseRoadPointsFlag(%q): expected error", bad)
		}
	}
}
