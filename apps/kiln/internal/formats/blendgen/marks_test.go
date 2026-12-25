package blendgen

import (
	"compress/gzip"
	"encoding/json"
	"math"
	"os"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// marksGolden is what testdata/gen/make_marks.py records of each mesh Blender 5.2 evaluates: its number of faces, which of the edge creases, edge bevel weights, vertex creases and vertex bevel weights it has, each vertex's position, crease and bevel weight, and each edge's ends, crease, bevel weight, seam and sharp mark.
type marksGolden map[string]struct {
	Faces  int
	Marked [4]bool
	Verts  [][5]float64
	Edges  [][10]float64
}

// TestModifiersCarryMarks holds the creases, bevel weights, seams and sharp marks the Mirror, Array and Weld modifiers carry onto their copies and merge, and the Subdivision Surface and weight-limited Bevel after them, to the meshes Blender evaluates: counts exactly, and by position, as kiln orders some elements its own way, each vertex and edge within 1e-4 and its marks within 1e-4.
func TestModifiersCarryMarks(t *testing.T) {
	f, err := os.Open("testdata/marks_b52.json.gz")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	zr, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	var want marksGolden
	if err := json.NewDecoder(zr).Decode(&want); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile("testdata/marks_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	sc, err := blend.Read(data)
	if err != nil {
		t.Fatal(err)
	}
	seen := 0
	for _, o := range sc.Objects {
		w, ok := want[o.Name]
		if !ok {
			continue
		}
		seen++
		t.Run(o.Name, func(t *testing.T) {
			m := o.Mesh
			for _, md := range o.Modifiers {
				eval := blend.Modifiers[md.Kind]
				if eval == nil {
					eval = Modifiers[md.Kind]
				}
				if m, err = eval(o, m, md); err != nil {
					t.Fatal(err)
				}
			}
			if len(m.Positions) != len(w.Verts) || len(m.Edges) != len(w.Edges) || m.Faces() != w.Faces {
				t.Fatalf("got %d vertices, %d edges and %d faces, want %d, %d and %d", len(m.Positions), len(m.Edges), m.Faces(), len(w.Verts), len(w.Edges), w.Faces)
			}
			if got := [4]bool{m.EdgeCrease != nil, m.EdgeBevelWeight != nil, m.VertexCrease != nil, m.VertexBevelWeight != nil}; got != w.Marked {
				t.Errorf("has edge creases, edge bevel weights, vertex creases and vertex bevel weights %v, want %v", got, w.Marked)
			}
			// Vertices and edges at one place, as copies left apart have, are told apart by their marks.
			near := func(got, want []float64) bool {
				for i := range got {
					if math.Abs(got[i]-want[i]) > 1e-4 {
						return false
					}
				}
				return true
			}
			usedVerts := make([]bool, len(m.Positions))
			for _, x := range w.Verts {
				ok := false
				for v, p := range m.Positions {
					q := f64(p)
					if !usedVerts[v] && near([]float64{q[0], q[1], q[2], float64(at(m.VertexCrease, v)), float64(at(m.VertexBevelWeight, v))}, x[:]) {
						usedVerts[v], ok = true, true
						break
					}
				}
				if !ok {
					t.Errorf("no vertex at %v with crease %v and bevel weight %v", x[:3], x[3], x[4])
				}
			}
			flag := func(b bool) float64 {
				if b {
					return 1
				}
				return 0
			}
			usedEdges := make([]bool, len(m.Edges))
			for _, x := range w.Edges {
				ok := false
				for e, ev := range m.Edges {
					if usedEdges[e] {
						continue
					}
					p, q := f64(m.Positions[ev[0]]), f64(m.Positions[ev[1]])
					marks := []float64{float64(at(m.EdgeCrease, e)), float64(at(m.EdgeBevelWeight, e)), flag(at(m.Seams, e)), flag(at(m.SharpEdges, e))}
					if near(append([]float64{p[0], p[1], p[2], q[0], q[1], q[2]}, marks...), x[:]) || near(append([]float64{q[0], q[1], q[2], p[0], p[1], p[2]}, marks...), x[:]) {
						usedEdges[e], ok = true, true
						break
					}
				}
				if !ok {
					t.Errorf("no edge from %v to %v with crease %v, bevel weight %v, seam %v and sharp mark %v", x[:3], x[3:6], x[6], x[7], x[8], x[9])
				}
			}
		})
	}
	if seen != len(want) {
		t.Errorf("the fixture has %d of the %d objects golden records", seen, len(want))
	}
}
