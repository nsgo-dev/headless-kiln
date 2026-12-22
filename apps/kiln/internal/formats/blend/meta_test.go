package blend

import (
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"testing"
)

// metaGolden is what testdata/gen/make_meta_fixtures.py records of the mesh Blender evaluates for each metaball base object.
type metaGolden struct {
	Blender string `json:"blender"`
	Objects map[string]struct {
		Vertices [][3]float64 `json:"vertices"`
		Faces    [][]int32    `json:"faces"`
	} `json:"objects"`
}

// TestMetaballsMatchBlender holds every metaball's mesh to Blender's: each of Blender's vertices within 2e-5 of one of ours, and the same faces over them, corner for corner and wound the same way. The tolerance covers the 5-decimal fixture and Blender's single-precision sums (4e-6 at worst for one object, 1e-5 in the family, whose members it brings into the base's space).
func TestMetaballsMatchBlender(t *testing.T) {
	const tol = 2e-5
	data, err := os.ReadFile("testdata/meta_b52.json")
	if err != nil {
		t.Fatal(err)
	}
	var g metaGolden
	if err := json.Unmarshal(data, &g); err != nil {
		t.Fatal(err)
	}
	sc := readFixture(t, "meta_b52")
	for _, w := range sc.Warnings {
		t.Errorf("warning: %+v", w)
	}
	byName := map[string]*Object{}
	for _, o := range sc.Objects {
		byName[o.Name] = o
	}
	// Family members are left empty; Fam.x is a family of its own.
	for _, n := range []string{"Fam.001", "Fam.002"} {
		if o := byName[n]; o == nil || o.Mesh != nil {
			t.Errorf("%s: want an empty family member, got %+v", n, o)
		}
	}
	if o := byName["ball"]; o == nil || len(o.Materials) != 1 || o.Materials[0] == nil || o.Materials[0].Name != "Red" {
		t.Errorf("ball's material slots are not [Red]")
	}
	names := make([]string, 0, len(g.Objects))
	for n := range g.Objects {
		names = append(names, n)
	}
	slices.Sort(names)
	for _, name := range names {
		want := g.Objects[name]
		t.Run(name, func(t *testing.T) {
			o := byName[name]
			if o == nil || o.Mesh == nil {
				t.Fatalf("no mesh for %s", name)
			}
			m := o.Mesh
			got := make([][3]float64, len(m.Positions))
			for i, p := range m.Positions {
				got[i] = [3]float64{float64(p[0]), float64(p[1]), float64(p[2])}
			}
			if len(got) != len(want.Vertices) {
				t.Errorf("%d vertices, Blender has %d", len(got), len(want.Vertices))
			}
			pair, worst := pairPoints(got, want.Vertices, tol)
			if slices.Contains(pair, -1) {
				unmatched := len(pair) - len(slices.DeleteFunc(slices.Clone(pair), func(i int) bool { return i < 0 }))
				t.Fatalf("%d of Blender's %d vertices have none of ours within %g", unmatched, len(want.Vertices), tol)
			}
			t.Logf("%d vertices, %d faces, worst %.1g from Blender's", len(got), m.Faces(), worst)
			// A face is its corners in our numbering, starting from the least so the winding is kept.
			face := func(fv []int32) string {
				s := slices.Clone(fv)
				k := slices.Index(s, slices.Min(s))
				s = append(s[k:], s[:k]...)
				return fmt.Sprint(s)
			}
			gotFaces := map[string]int{}
			for f := range m.Faces() {
				a, b := m.Face(f)
				gotFaces[face(m.CornerVerts[a:b])]++
			}
			missing := 0
			for _, fv := range want.Faces {
				mapped := make([]int32, len(fv))
				for i, v := range fv {
					mapped[i] = int32(pair[v])
				}
				if k := face(mapped); gotFaces[k] > 0 {
					gotFaces[k]--
				} else {
					missing++
				}
			}
			if missing > 0 || m.Faces() != len(want.Faces) {
				t.Errorf("%d faces, Blender has %d; %d of Blender's are not among ours", m.Faces(), len(want.Faces), missing)
			}
		})
	}
}
