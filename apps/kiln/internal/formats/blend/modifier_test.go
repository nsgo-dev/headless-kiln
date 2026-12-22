package blend

import (
	"fmt"
	"math"
	"testing"
)

// goldenEvaluated is a mesh as Blender evaluates it through the object's modifiers, in the object's own space.
type goldenEvaluated struct {
	Vertices, Faces int
	// Corners are each corner's position, normal and first UV, sorted.
	Corners [][]float64
	Weights []struct {
		Co      []float64
		Weights map[string]float64
	}
}

// evaluate runs o's modifiers on its mesh in stack order, as the importer does.
func evaluate(o *Object) (*Mesh, error) {
	m := o.Mesh
	for _, md := range o.Modifiers {
		f := Modifiers[md.Kind]
		if f == nil {
			return nil, fmt.Errorf("modifier %s (%s) has no evaluator", md.Name, md.Kind)
		}
		var err error
		if m, err = f(o, m, md); err != nil {
			return nil, fmt.Errorf("modifier %s: %w", md.Name, err)
		}
	}
	return m, nil
}

// TestModifiersMatchBlender evaluates every object of the modifier stack fixture and compares the mesh with the one Blender 5.2 evaluated: element counts, every corner's position, normal and UV, and every vertex's weights.
func TestModifiersMatchBlender(t *testing.T) {
	want := loadGolden(t)["modstack_b52"].Evaluated
	if len(want) == 0 {
		t.Fatal("modstack_b52 has no evaluated meshes in golden.json")
	}
	sc := readFixture(t, "modstack_b52")
	byName := map[string]*Object{}
	for _, o := range sc.Objects {
		byName[o.Name] = o
	}
	for name, w := range want {
		t.Run(name, func(t *testing.T) {
			o := byName[name]
			if o == nil {
				t.Fatal("object missing")
			}
			m, err := evaluate(o)
			if err != nil {
				t.Fatal(err)
			}
			if len(m.Positions) != w.Vertices || m.Faces() != w.Faces {
				t.Errorf("got %d vertices and %d faces, want %d and %d", len(m.Positions), m.Faces(), w.Vertices, w.Faces)
			}
			normals := m.CornerNormals(m.version)
			got := make([][]float64, len(m.CornerVerts))
			for c, v := range m.CornerVerts {
				p, n := m.Positions[v], normals[c]
				got[c] = []float64{float64(p[0]), float64(p[1]), float64(p[2]), float64(n[0]), float64(n[1]), float64(n[2])}
				if len(m.UVs) > 0 {
					uv := m.UVs[0].Data[c]
					got[c] = append(got[c], float64(uv[0]), float64(uv[1]))
				}
			}
			// Positions and UVs are recorded to 1e-5 and normals to 1e-4.
			tol := []float64{2e-4, 2e-4, 2e-4, 2e-3, 2e-3, 2e-3, 2e-4, 2e-4}
			if missing := unmatched(w.Corners, got, tol); len(missing) > 0 {
				t.Errorf("%d of %d corners Blender evaluates are missing, such as %v", len(missing), len(w.Corners), missing[0])
			}
			groups := o.VertexGroups
			if len(m.VertexGroups) > 0 {
				groups = m.VertexGroups
			}
			for _, wv := range w.Weights {
				if !hasWeights(m, groups, wv.Co, wv.Weights) {
					t.Errorf("no vertex at %v weighs %v", wv.Co, wv.Weights)
				}
			}
		})
	}
}

// unmatched pairs each want row with a distinct got row within tol, column by column, and returns the want rows left over.
func unmatched(want, got [][]float64, tol []float64) [][]float64 {
	used := make([]bool, len(got))
	var left [][]float64
	for _, w := range want {
		found := false
		for i, g := range got {
			if used[i] || len(g) != len(w) {
				continue
			}
			ok := true
			for k := range w {
				if math.Abs(w[k]-g[k]) > tol[k] {
					ok = false
					break
				}
			}
			if ok {
				used[i], found = true, true
				break
			}
		}
		if !found {
			left = append(left, w)
		}
	}
	return left
}

// hasWeights says whether some vertex of m at co carries exactly the given weights by group name.
func hasWeights(m *Mesh, groups []string, co []float64, want map[string]float64) bool {
	for v, p := range m.Positions {
		if math.Abs(float64(p[0])-co[0]) > 2e-4 || math.Abs(float64(p[1])-co[1]) > 2e-4 || math.Abs(float64(p[2])-co[2]) > 2e-4 {
			continue
		}
		got := map[string]float64{}
		for _, w := range m.Weights[v] {
			if w.Group < len(groups) {
				got[groups[w.Group]] = float64(w.Weight)
			}
		}
		if len(got) != len(want) {
			continue
		}
		ok := true
		for g, x := range want {
			if y, has := got[g]; !has || math.Abs(x-y) > 1e-4 {
				ok = false
			}
		}
		if ok {
			return true
		}
	}
	return false
}
