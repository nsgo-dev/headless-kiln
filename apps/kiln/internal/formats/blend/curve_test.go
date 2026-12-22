package blend

import (
	"encoding/json"
	"math"
	"os"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend/blendcurve"
)

// curveGolden is what testdata/gen/make_curve_fixtures.py records of the mesh Blender evaluates for each curve and surface object.
type curveGolden struct {
	Blender string `json:"blender"`
	Objects map[string]struct {
		Vertices      [][3]float64 `json:"vertices"`
		Edges         int          `json:"edges"`
		Faces         [][]int32    `json:"faces"`
		MaterialIndex []int32      `json:"materialIndex"`
		Smooth        []bool       `json:"smooth"`
		UV            [][2]float64 `json:"uv"`
	} `json:"objects"`
}

// TestCurvesMatchBlender holds every curve and surface object's mesh to Blender's: the same vertices in the same order within 1e-4, the same quads corner for corner with their UVs, and as many triangles (caps and fills, which Blender triangulates its own way) facing the same way over the same vertices.
func TestCurvesMatchBlender(t *testing.T) {
	data, err := os.ReadFile("testdata/curves_b52.json")
	if err != nil {
		t.Fatal(err)
	}
	var g curveGolden
	if err := json.Unmarshal(data, &g); err != nil {
		t.Fatal(err)
	}
	sc := readFixture(t, "curves_b52")
	byName := map[string]*Object{}
	for _, o := range sc.Objects {
		byName[o.Name] = o
	}
	for _, w := range sc.Warnings {
		t.Logf("warning: %+v", w)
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
			if len(want.Faces) == 0 {
				if len(m.Edges) != want.Edges {
					t.Errorf("%d edges, Blender has %d", len(m.Edges), want.Edges)
				}
				return
			}
			bad := 0
			for f := range want.Faces {
				a, b := m.Face(f)
				got := m.CornerVerts[a:b]
				wf := want.Faces[f]
				if len(got) != len(wf) {
					t.Fatalf("face %d has %d corners, Blender's %d", f, len(got), len(wf))
				}
				if len(wf) == 3 {
					if gn, wn := triNormal(m.Positions, got), triNormalF(want.Vertices, wf); gn[0]*wn[0]+gn[1]*wn[1]+gn[2]*wn[2] < 0 {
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
			if !slices.Equal(m.MaterialIndex, want.MaterialIndex) {
				t.Errorf("material index %v, Blender's %v", m.MaterialIndex, want.MaterialIndex)
			}
			for f, s := range want.Smooth {
				if m.SharpFaces[f] == s {
					t.Errorf("face %d smooth is %v, Blender's %v", f, !m.SharpFaces[f], s)
					break
				}
			}
		})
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

// TestCurveKnots holds blendcurve's knot vectors to the ones Blender saved with each NURBS spline and surface of the fixture: uniform, endpoint, Bezier and cyclic, alone and together.
func TestCurveKnots(t *testing.T) {
	data, err := os.ReadFile("testdata/curves_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	f, err := Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	r := &reader{f: f}
	checked := 0
	for _, b := range f.BlocksByCode(IDCode("CU")) {
		cu := f.View(b)
		splines := r.splines(cu)
		for i, nu := range cu.List("nurb") {
			for _, d := range []struct {
				field string
				dir   blendcurve.Dir
			}{{"knotsu", splines[i].U}, {"knotsv", splines[i].V}} {
				kb := nu.Deref(d.field)
				if kb == nil || splines[i].Type != blendcurve.NURBS {
					continue
				}
				if d.field == "knotsv" && splines[i].V.Points < 2 {
					continue
				}
				saved := f.Float32s(kb)
				want := d.dir.Knots()
				if len(saved) < len(want) {
					t.Errorf("%s spline %d %s: Blender saved %d knots, want %d", cu.IDName(), i, d.field, len(saved), len(want))
					continue
				}
				for k, w := range want {
					if math.Abs(float64(saved[k])-w) > 1e-6 {
						t.Errorf("%s spline %d %s: knots %v, Blender's %v", cu.IDName(), i, d.field, want, saved[:len(want)])
						break
					}
				}
				checked++
			}
		}
	}
	if checked < 10 {
		t.Errorf("checked %d knot vectors", checked)
	}
}
