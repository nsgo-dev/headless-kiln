package blendmod

import "testing"

// TestLatticeObjectModifiersMatchBlender runs the Lattice modifiers of the lattice fixture (testdata/gen/make_latticeobj_fixtures.py), whose lattice objects carry hooks, an armature over their vertex groups, a cast and a stack of them, or have Outside set with an inner point edited after, and compares each vertex with where Blender 5.2 moves it, within 1e-4 of the mesh's bounding-box diagonal.
func TestLatticeObjectModifiersMatchBlender(t *testing.T) {
	sc, golden := loadDeformFixture(t, "latticeobj_b52")
	seen := 0
	for _, o := range sc.Objects {
		if o.Mesh == nil || o.Type != "mesh" {
			continue
		}
		seen++
		t.Run(o.Name, func(t *testing.T) {
			m, err := evaluate(o)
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
