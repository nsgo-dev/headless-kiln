package blendcurve_test

import (
	"encoding/json"
	"math"
	"os"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// TestBevelsMatchBlender holds every curve object of testdata/bevels_b52.blend (testdata/gen/make_bevel_fixtures.py) to the mesh Blender evaluates for it: the same vertices in the same order within 1e-4, the same quads corner for corner with their UVs, and as many triangles facing the same way; and checks that none of them is reported.
func TestBevelsMatchBlender(t *testing.T) {
	raw, err := os.ReadFile("testdata/bevels_b52.json")
	if err != nil {
		t.Fatal(err)
	}
	var g struct {
		Objects map[string]struct {
			Vertices [][3]float64
			Faces    [][]int32
			UV       [][2]float64
		}
	}
	if err := json.Unmarshal(raw, &g); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile("testdata/bevels_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	sc, err := blend.Read(data)
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range sc.Warnings {
		if _, ok := g.Objects[w.Target]; ok {
			t.Errorf("warning: %+v", w)
		}
	}
	seen := 0
	for _, o := range sc.Objects {
		want, ok := g.Objects[o.Name]
		if !ok {
			continue
		}
		seen++
		t.Run(o.Name, func(t *testing.T) {
			m := o.Mesh
			if m == nil {
				t.Fatal("no mesh")
			}
			if len(m.Positions) != len(want.Vertices) {
				t.Fatalf("%d vertices, Blender has %d", len(m.Positions), len(want.Vertices))
			}
			off, worst := 0, 0.0
			for i, p := range m.Positions {
				for k := range 3 {
					d := math.Abs(float64(p[k]) - want.Vertices[i][k])
					worst = max(worst, d)
					if d > 1e-4 {
						if off++; off <= 4 {
							t.Errorf("vertex %d is %v, Blender's %v", i, p, want.Vertices[i])
						}
						break
					}
				}
			}
			if off > 0 {
				t.Errorf("%d of %d vertices are off", off, len(m.Positions))
			}
			t.Logf("%d vertices within %.1g of Blender's", len(m.Positions), worst)
			if m.Faces() != len(want.Faces) {
				t.Fatalf("%d faces, Blender has %d", m.Faces(), len(want.Faces))
			}
			bad := 0
			for f, wf := range want.Faces {
				a, b := m.Face(f)
				got := m.CornerVerts[a:b]
				if len(got) != len(wf) {
					t.Fatalf("face %d has %d corners, Blender's %d", f, len(got), len(wf))
				}
				if len(wf) == 3 {
					// Blender triangulates caps its own way: a triangle need only face the same way as its, where its has an area to face with.
					wn := triNormalF(want.Vertices, wf)
					if dot(wn, wn) < 1e-18 {
						continue
					}
					if dot(triNormal(m.Positions, got), wn) < 0 {
						if bad++; bad < 4 {
							t.Errorf("triangle %d %v faces away from Blender's %v", f, got, wf)
						}
					}
					continue
				}
				if !slices.Equal(got, wf) {
					if bad++; bad < 4 {
						t.Errorf("face %d is %v, Blender's %v", f, got, wf)
					}
					continue
				}
				for c := a; c < b; c++ {
					uv := m.UVs[0].Data[c]
					if math.Abs(float64(uv[0])-want.UV[c][0]) > 1e-4 || math.Abs(float64(uv[1])-want.UV[c][1]) > 1e-4 {
						if bad++; bad < 4 {
							t.Errorf("face %d corner %d UV %v, Blender's %v", f, c-a, uv, want.UV[c])
						}
						break
					}
				}
			}
		})
	}
	if seen != len(g.Objects) {
		t.Errorf("read %d of the fixture's %d curve objects", seen, len(g.Objects))
	}
}

func triNormal(p [][3]float32, f []int32) [3]float64 {
	var q [3][3]float64
	for i, v := range f[:3] {
		q[i] = [3]float64{float64(p[v][0]), float64(p[v][1]), float64(p[v][2])}
	}
	return cross3(sub3(q[1], q[0]), sub3(q[2], q[0]))
}

func triNormalF(p [][3]float64, f []int32) [3]float64 {
	return cross3(sub3(p[f[1]], p[f[0]]), sub3(p[f[2]], p[f[0]]))
}

func sub3(a, b [3]float64) [3]float64 { return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }

func cross3(a, b [3]float64) [3]float64 {
	return [3]float64{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}

func dot(a, b [3]float64) float64 { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }
