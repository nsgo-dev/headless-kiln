package scenevertex

import (
	"encoding/json"
	"math"
	"os"
	"testing"
)

// TestOceanDispersionMatchesBlender compares each wave's angular frequency with the one measured from Blender's Ocean modifier in testdata/ocean_blender.json (written by testdata/gen/ocean.py), in deep and shallow water.
func TestOceanDispersionMatchesBlender(t *testing.T) {
	data, err := os.ReadFile("testdata/ocean_blender.json")
	if err != nil {
		t.Fatal(err)
	}
	var g struct {
		SpatialSize float64 `json:"spatialSize"`
		Cases       []struct {
			Depth      float64      `json:"depth"`
			Resolution int          `json:"resolution"`
			Modes      [][3]float64 `json:"modes"`
		} `json:"cases"`
	}
	if err := json.Unmarshal(data, &g); err != nil {
		t.Fatal(err)
	}
	if len(g.Cases) == 0 {
		t.Fatal("golden has no cases")
	}
	for _, c := range g.Cases {
		o := DefaultOceanOptions()
		o.Resolution, o.SpatialSize, o.Depth = c.Resolution, g.SpatialSize, c.Depth
		oc, err := NewOcean(o)
		if err != nil {
			t.Fatal(err)
		}
		n := c.Resolution
		worst := 0.0
		for _, m := range c.Modes {
			i, j := (int(m[0])+n)%n, (int(m[1])+n)%n
			got := oc.omega[j*n+i]
			worst = max(worst, math.Abs(got-m[2])/m[2])
		}
		t.Logf("depth %g: %d modes, max relative error %.3g", c.Depth, len(c.Modes), worst)
		if worst > 1e-4 {
			t.Errorf("depth %g: angular frequency off Blender's by %.3g", c.Depth, worst)
		}
	}
}
