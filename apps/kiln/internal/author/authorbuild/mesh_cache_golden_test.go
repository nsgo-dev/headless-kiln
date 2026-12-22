package authorbuild

import (
	"encoding/json"
	"math"
	"os"
	"testing"
)

// TestMeshCacheRangeMatchesBlender reads a three-frame cache at the evaluation frames Blender 5.2's Mesh Cache modifier read it at in Custom play mode; testdata/gen/mesh_cache.py writes the golden.
func TestMeshCacheRangeMatchesBlender(t *testing.T) {
	raw, err := os.ReadFile("testdata/mesh_cache.json")
	if err != nil {
		t.Fatal(err)
	}
	var g struct {
		Xs     []float64
		Frames []float64
		Read   map[string][]float64
	}
	if err := json.Unmarshal(raw, &g); err != nil {
		t.Fatal(err)
	}
	if len(g.Read) != 2 {
		t.Fatalf("golden holds %d interpolation modes", len(g.Read))
	}
	var worst float64
	for mode, want := range g.Read {
		for k, f := range g.Frames {
			// Blender keeps the evaluation frame as a float32.
			i0, i1, a := meshCacheRange(float64(float32(f)), mode == "linear", len(g.Xs))
			got := g.Xs[i0]*(1-a) + g.Xs[i1]*a
			worst = max(worst, math.Abs(got-want[k]))
			if math.Abs(got-want[k]) > 1e-4 {
				t.Errorf("%s frame %g: read %v (frames %d, %d at %g), Blender %v", mode, f, got, i0, i1, a, want[k])
			}
		}
	}
	t.Logf("max error vs Blender %.3g", worst)
}
