package blendmod

import (
	"strings"
	"testing"
)

// TestDeform3MatchesBlender runs every object's modifiers of the third deform fixture (testdata/gen/make_deform3_fixtures.py), the deformers that keep bind data, and compares each vertex with where Blender 5.2 moves it, within 1e-4 of the mesh's bounding-box diagonal; the objects with settings kiln reports must fail with an error naming them.
func TestDeform3MatchesBlender(t *testing.T) {
	sc, golden := loadDeformFixture(t, "deform3_b52")
	reported := map[string]string{
		"MeshDeformDynamic": "dynamic bind",
		"LaplacianBound":    "bound Laplacian Deform",
	}
	seen := 0
	for _, o := range sc.Objects {
		if o.Mesh == nil || o.Type != "mesh" {
			continue
		}
		seen++
		t.Run(o.Name, func(t *testing.T) {
			m, err := evaluate(o)
			if msg, ok := reported[o.Name]; ok {
				if err == nil || !strings.Contains(err.Error(), msg) {
					t.Fatalf("got error %v, want one naming %q", err, msg)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			checkPositions(t, o.Name, m.Positions, golden.Deformed[o.Name])
		})
	}
	if seen != len(golden.Deformed) {
		t.Errorf("the fixture has %d mesh objects, its golden %d", seen, len(golden.Deformed))
	}
}
