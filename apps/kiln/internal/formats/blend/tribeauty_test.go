package blend

import (
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"testing"
)

// orderFree are the objects whose triangles Blender lists in an order kiln does not follow: n-gons the Beauty method flips more than one diagonal of.
var orderFree = map[string]bool{"NgonsBeauty": true}

// TestTriangulateMatchesBlender runs the Triangulate modifiers of testdata/gen/make_tribeauty_fixtures.py, every quad method on random, concave and bent quads and the Beauty and Clip methods on random n-gons, and holds the triangles each object ends with and its edges to Blender 5.2's in Blender's order, from the same corner and along the same direction; orderFree objects' triangles are held only as vertex triples in any order, the share of them in Blender's order logged.
func TestTriangulateMatchesBlender(t *testing.T) {
	data, err := os.ReadFile("testdata/deform/tribeauty_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	sc, err := Read(data)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile("testdata/deform/tribeauty_b52.json")
	if err != nil {
		t.Fatal(err)
	}
	var golden struct {
		Triangles map[string][][3]int32 `json:"triangles"`
		Edges     map[string][][2]int32 `json:"edges"`
	}
	if err := json.Unmarshal(raw, &golden); err != nil {
		t.Fatal(err)
	}
	// key names a triangle by its vertices, from the lowest round, so that where Blender starts it does not matter.
	key := func(t [3]int32) string {
		for t[0] > t[1] || t[0] > t[2] {
			t = [3]int32{t[1], t[2], t[0]}
		}
		return fmt.Sprint(t)
	}
	seen := 0
	for _, o := range sc.Objects {
		want, ok := golden.Triangles[o.Name]
		if !ok || o.Mesh == nil {
			continue
		}
		seen++
		t.Run(o.Name, func(t *testing.T) {
			m := o.Mesh
			for _, md := range o.Modifiers {
				if m, err = Modifiers[md.Kind](o, m, md); err != nil {
					t.Fatal(err)
				}
			}
			var got [][3]int32
			for f := range len(m.FaceOffsets) - 1 {
				c := m.CornerVerts[m.FaceOffsets[f]:m.FaceOffsets[f+1]]
				got = append(got, [3]int32{c[0], c[1], c[2]})
			}
			if len(got) != len(want) {
				t.Fatalf("%d triangles, Blender %d", len(got), len(want))
			}
			if !orderFree[o.Name] {
				for f := range want {
					if got[f] != want[f] {
						t.Fatalf("triangle %d is %v, Blender's %v", f, got[f], want[f])
					}
				}
				if !slices.Equal(m.Edges, golden.Edges[o.Name]) {
					t.Fatalf("edges %v, Blender's %v", m.Edges, golden.Edges[o.Name])
				}
				return
			}
			var gotKeys, exp []string
			inOrder := 0
			for f := range want {
				gotKeys = append(gotKeys, key(got[f]))
				exp = append(exp, key(want[f]))
				if got[f] == want[f] {
					inOrder++
				}
			}
			slices.Sort(gotKeys)
			slices.Sort(exp)
			if !slices.Equal(gotKeys, exp) {
				t.Errorf("the triangles are not Blender's")
			}
			t.Logf("%d of %d triangles in Blender's place", inOrder, len(want))
		})
	}
	if seen != len(golden.Triangles) {
		t.Errorf("the fixture has %d of its %d objects", seen, len(golden.Triangles))
	}
}
