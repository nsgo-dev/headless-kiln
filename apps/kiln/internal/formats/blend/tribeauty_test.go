package blend

import (
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"testing"
)

// TestTriangulateBeautyMatchesBlender runs the Triangulate modifiers of testdata/gen/make_tribeauty_fixtures.py, Beauty on random, concave and bent quads and on random n-gons, and compares the triangles each object ends with to Blender 5.2's, as vertex triples in any order.
func TestTriangulateBeautyMatchesBlender(t *testing.T) {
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
			var got, exp []string
			for f := range len(m.FaceOffsets) - 1 {
				c := m.CornerVerts[m.FaceOffsets[f]:m.FaceOffsets[f+1]]
				got = append(got, key([3]int32{c[0], c[1], c[2]}))
			}
			for _, w := range want {
				exp = append(exp, key(w))
			}
			slices.Sort(got)
			slices.Sort(exp)
			missing := 0
			for _, k := range exp {
				if _, found := slices.BinarySearch(got, k); !found {
					missing++
				}
			}
			if len(got) != len(exp) || missing > 0 {
				t.Errorf("%d triangles, Blender %d; %d of Blender's are not among them", len(got), len(exp), missing)
			}
		})
	}
	if seen != len(golden.Triangles) {
		t.Errorf("the fixture has %d of its %d objects", seen, len(golden.Triangles))
	}
}
