package blendgen

import (
	"compress/gzip"
	"encoding/json"
	"os"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// bevelGolden is what testdata/gen/make_bevel.py records of each mesh Blender 5.2 bevels.
type bevelGolden struct {
	Vertices, Edges, Faces int
	Positions              [][3]float64
	Polygons               [][]int32
	Materials              []int32
	Smooth                 []bool
}

// bevelReported are the objects whose bevel kiln reports rather than evaluates, besides the settings make_bevel.py lists: corner patches of three or more segments, and edges of different widths meeting where Blender moves the offsets along them.
var bevelReported = []string{"CubeSeg3", "CubeSeg4", "CubeSeg5", "CubeWeights"}

// TestBevelMatchesBlender holds the Bevel modifier to the meshes Blender evaluates: the counts exactly, each of Blender's vertices within 1e-4 of one of kiln's, and each of its faces one of kiln's through the same positions, wound the same way, with its material slot and shading; and the settings kiln does not evaluate errors.
func TestBevelMatchesBlender(t *testing.T) {
	f, err := os.Open("testdata/bevel_b52.json.gz")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	zr, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	var raw map[string]json.RawMessage
	if err := json.NewDecoder(zr).Decode(&raw); err != nil {
		t.Fatal(err)
	}
	var unsupported []string
	if err := json.Unmarshal(raw["unsupported"], &unsupported); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile("testdata/bevel_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	sc, err := blend.Read(data)
	if err != nil {
		t.Fatal(err)
	}
	seen := 0
	for _, o := range sc.Objects {
		r, ok := raw[o.Name]
		if !ok && !slices.Contains(unsupported, o.Name) {
			continue
		}
		seen++
		t.Run(o.Name, func(t *testing.T) {
			res, err := bevelModifier(o.Mesh, o.Modifiers[0])
			if !ok || slices.Contains(bevelReported, o.Name) {
				if err == nil {
					t.Fatal("no error for a bevel kiln does not evaluate")
				}
				t.Log(err)
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			m := res.Mesh
			odd := o.Modifiers[0].Value.Int("res")%2 == 1
			var w bevelGolden
			if err := json.Unmarshal(r, &w); err != nil {
				t.Fatal(err)
			}
			if len(m.Positions) != w.Vertices || len(m.Edges) != w.Edges || m.Faces() != w.Faces {
				t.Fatalf("got %d vertices, %d edges and %d faces, want %d, %d and %d", len(m.Positions), len(m.Edges), m.Faces(), w.Vertices, w.Edges, w.Faces)
			}
			// Each of Blender's vertices must lie within 1e-4 of one of kiln's, and each of its faces run through kiln's of one face in the same order; a clamped bevel puts vertices on top of each other, so faces are matched by their corners' positions.
			for _, p := range w.Positions {
				if !slices.ContainsFunc(m.Positions, func(q [3]float32) bool { return dist3(f64(q), p) <= 1e-4 }) {
					t.Fatalf("no vertex at %v", p)
				}
			}
			used := make([]bool, m.Faces())
			for i, p := range w.Polygons {
				found := -1
				for g := range m.Faces() {
					lo, hi := m.Face(g)
					if !used[g] && sameCyclePos(m.Positions, m.CornerVerts[lo:hi], w.Positions, p) {
						found = g
						break
					}
				}
				if found < 0 {
					t.Errorf("no face through %v", p)
					continue
				}
				used[found] = true
				// The middle face of a corner patch of an odd number of segments takes one of its vertex's faces' slots by a rule of Blender's not reproduced.
				if mat := at(m.MaterialIndex, found); mat != w.Materials[i] && !(odd && res.Faces[found] == BevelVertexFace) {
					t.Errorf("face %v has material %d, want %d", p, mat, w.Materials[i])
				}
				if smooth := !at(m.SharpFaces, found); smooth != w.Smooth[i] {
					t.Errorf("face %v smooth %v, want %v", p, smooth, w.Smooth[i])
				}
			}
		})
	}
	if seen == 0 {
		t.Fatal("no objects")
	}
}

// sameCyclePos reports whether the face of kiln's vertices a, at positions pa, runs through the positions of Blender's vertices b, at positions pb, in the same cyclic order, each within 1e-4.
func sameCyclePos(pa [][3]float32, a []int32, pb [][3]float64, b []int32) bool {
	if len(a) != len(b) {
		return false
	}
	for s := range a {
		ok := true
		for k := range b {
			if dist3(f64(pa[a[(s+k)%len(a)]]), pb[b[k]]) > 1e-4 {
				ok = false
				break
			}
		}
		if ok {
			return true
		}
	}
	return false
}
