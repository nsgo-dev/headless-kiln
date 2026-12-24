package blendmod

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// TestSurfaceDeformFarBind runs the Surface Deform modifiers of testdata/gen/make_surfacedeform_fixtures.py, cubes bound tens of units from their targets, one target left as it was bound and one jittered and stretched since, with the objects turned and scaled in one case, and holds every vertex to where Blender 5.2 moves it within 1e-4 of the mesh's bounding-box diagonal. A vertex bound that far shows Blender's float32 rounding, which kiln has to follow.
func TestSurfaceDeformFarBind(t *testing.T) {
	data, err := os.ReadFile("testdata/surfacedeform_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	sc, err := blend.Read(data)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile("testdata/surfacedeform_b52.json")
	if err != nil {
		t.Fatal(err)
	}
	var golden deformGolden
	if err := json.Unmarshal(raw, &golden); err != nil {
		t.Fatal(err)
	}
	seen := 0
	for _, o := range sc.Objects {
		want, ok := golden.Deformed[o.Name]
		if !ok {
			continue
		}
		seen++
		t.Run(o.Name, func(t *testing.T) {
			m, err := evaluate(o)
			if err != nil {
				t.Fatal(err)
			}
			checkPositions(t, o.Name, m.Positions, want)
		})
	}
	if seen != len(golden.Deformed) || seen != 3 {
		t.Errorf("ran %d of the golden's %d objects, want 3", seen, len(golden.Deformed))
	}
}
