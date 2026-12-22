package subdiv

import (
	"math"
	"testing"
)

// cube is the cube from -1 to 1 with outward faces.
func cube() (Mesh, [][3]float64) {
	p := [][3]float64{{-1, -1, -1}, {1, -1, -1}, {1, 1, -1}, {-1, 1, -1}, {-1, -1, 1}, {1, -1, 1}, {1, 1, 1}, {-1, 1, 1}}
	faces := [][]int32{{0, 3, 2, 1}, {4, 5, 6, 7}, {0, 1, 5, 4}, {1, 2, 6, 5}, {2, 3, 7, 6}, {3, 0, 4, 7}}
	m := Mesh{NumVerts: 8, FaceOffsets: []int32{0}}
	for _, f := range faces {
		m.CornerVerts = append(m.CornerVerts, f...)
		m.FaceOffsets = append(m.FaceOffsets, int32(len(m.CornerVerts)))
	}
	return m, p
}

func near(a, b [3]float64) bool {
	for i := range a {
		if math.Abs(a[i]-b[i]) > 1e-12 {
			return false
		}
	}
	return true
}

// TestSubdivideCube checks one Catmull-Clark step of a cube against the rules worked by hand: a corner moves to 5/9 of the way out, an edge point averages its ends and the two face points, and fully creased edges keep the corners and halve the edges.
func TestSubdivideCube(t *testing.T) {
	m, p := cube()
	s, err := Subdivide(m, Options{Levels: 1})
	if err != nil {
		t.Fatal(err)
	}
	if s.NumVerts != 26 || len(s.Edges) != 48 || len(s.FaceOffsets)-1 != 24 {
		t.Fatalf("%d vertices, %d edges, %d faces; want 26, 48, 24", s.NumVerts, len(s.Edges), len(s.FaceOffsets)-1)
	}
	got := s.Positions(p)
	if c := 5.0 / 9; !near(got[6], [3]float64{c, c, c}) {
		t.Errorf("corner %v, want 5/9 out", got[6])
	}
	if !hasPoint(got, [3]float64{0, 0.75, 0.75}) {
		t.Error("no edge point at (0, 0.75, 0.75)")
	}

	m.EdgeSharpness = make([]float64, 12)
	m.Edges = [][2]int32{{0, 1}, {1, 2}, {2, 3}, {3, 0}, {4, 5}, {5, 6}, {6, 7}, {7, 4}, {0, 4}, {1, 5}, {2, 6}, {3, 7}}
	for i := range m.EdgeSharpness {
		m.EdgeSharpness[i] = Infinite
	}
	s, err = Subdivide(m, Options{Levels: 1})
	if err != nil {
		t.Fatal(err)
	}
	got = s.Positions(p)
	if !near(got[6], p[6]) {
		t.Errorf("creased corner %v, want it kept at %v", got[6], p[6])
	}
	if !hasPoint(got, [3]float64{0, 1, 1}) {
		t.Error("no creased edge point at the midpoint (0, 1, 1)")
	}
}

func hasPoint(ps [][3]float64, q [3]float64) bool {
	for _, x := range ps {
		if near(x, q) {
			return true
		}
	}
	return false
}
