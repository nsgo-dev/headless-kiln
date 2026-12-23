package blendsim

import (
	"encoding/json"
	"maps"
	"math"
	"os"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// TestPhysicsModifiersLeaveTheMesh evaluates the meshes of testdata/physics_b52.blend, which carry the Collision and Surface modifiers alone and between modifiers that change the mesh, and holds them to the meshes Blender evaluates: the same counts, positions within 1e-4 and faces.
func TestPhysicsModifiersLeaveTheMesh(t *testing.T) {
	data, err := os.ReadFile("testdata/physics_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	sc, err := blend.Read(data)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile("testdata/physics_b52.json")
	if err != nil {
		t.Fatal(err)
	}
	var want map[string]struct {
		Vertices, Edges, Faces int
		Positions              [][3]float64
		Polygons               [][]int32
	}
	if err := json.Unmarshal(raw, &want); err != nil {
		t.Fatal(err)
	}
	mods := maps.Clone(blend.Modifiers)
	maps.Copy(mods, Modifiers)
	seen := 0
	for _, o := range sc.Objects {
		w, ok := want[o.Name]
		if !ok {
			continue
		}
		seen++
		m := o.Mesh
		for _, md := range o.Modifiers {
			f := mods[md.Kind]
			if f == nil {
				t.Fatalf("%s: the %s modifier has no evaluator", o.Name, md.Kind)
			}
			if m, err = f(o, m, md); err != nil {
				t.Fatalf("%s: %s: %v", o.Name, md.Kind, err)
			}
		}
		if len(m.Positions) != w.Vertices || len(m.Edges) != w.Edges || m.Faces() != w.Faces {
			t.Fatalf("%s: %d vertices, %d edges and %d faces, want %d, %d and %d", o.Name, len(m.Positions), len(m.Edges), m.Faces(), w.Vertices, w.Edges, w.Faces)
		}
		for i, p := range m.Positions {
			for k := range 3 {
				if math.Abs(float64(p[k])-w.Positions[i][k]) > 1e-4 {
					t.Fatalf("%s: vertex %d at %v, want %v", o.Name, i, p, w.Positions[i])
				}
			}
		}
		for f := range m.Faces() {
			a, b := m.Face(f)
			if !slices.Equal(m.CornerVerts[a:b], w.Polygons[f]) {
				t.Fatalf("%s: face %d is %v, want %v", o.Name, f, m.CornerVerts[a:b], w.Polygons[f])
			}
		}
	}
	if seen != len(want) {
		t.Errorf("the fixture has %d of the %d objects the golden records", seen, len(want))
	}
}
