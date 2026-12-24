package blendmod

import (
	"cmp"
	"compress/gzip"
	"encoding/json"
	"os"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// arrayGolden is one mesh of testdata/arraycaps_b52.json.gz as Blender 5.2 evaluates it.
type arrayGolden struct {
	Positions [][3]float64
	Polygons  [][]int32
	Materials []int32
	Smooth    []bool
	UV        [][2]float64
	Col       [][4]float64
	G1        []float64
	Sharp     [][2]int32
	Edges     int
}

// TestArrayCapsAndFitCurveMatchBlender evaluates every Array modifier of the fixture testdata/gen/make_array_caps.py makes, with start and end caps (a cap's own modifiers first), merges and First Last, and fitted to curves of each spline type, and compares the mesh with Blender's: positions within 1e-4 of its bounding box's diagonal, and its faces, material slots, shading, UV map, colours, weights and sharp edges.
func TestArrayCapsAndFitCurveMatchBlender(t *testing.T) {
	data, err := os.ReadFile("testdata/arraycaps_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	sc, err := blend.Read(data)
	if err != nil {
		t.Fatal(err)
	}
	f, err := os.Open("testdata/arraycaps_b52.json.gz")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	zr, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	var golden map[string]arrayGolden
	if err := json.NewDecoder(zr).Decode(&golden); err != nil {
		t.Fatal(err)
	}
	seen := 0
	for _, o := range sc.Objects {
		want, ok := golden[o.Name]
		if !ok {
			continue
		}
		seen++
		t.Run(o.Name, func(t *testing.T) {
			m, err := evaluateWithCaps(o)
			if err != nil {
				t.Fatal(err)
			}
			checkPositions(t, o.Name, m.Positions, want.Positions)
			var faces [][]int32
			for fi := range m.Faces() {
				a, b := m.Face(fi)
				faces = append(faces, m.CornerVerts[a:b])
			}
			if !slices.EqualFunc(faces, want.Polygons, slices.Equal) {
				t.Fatalf("faces %v, want %v", faces, want.Polygons)
			}
			mats := make([]int32, m.Faces())
			copy(mats, m.MaterialIndex)
			if !slices.Equal(mats, want.Materials) {
				t.Errorf("material slots %v, want %v", mats, want.Materials)
			}
			smooth := make([]bool, m.Faces())
			for i := range smooth {
				smooth[i] = i >= len(m.SharpFaces) || !m.SharpFaces[i]
			}
			if !slices.Equal(smooth, want.Smooth) {
				t.Errorf("smooth faces %v, want %v", smooth, want.Smooth)
			}
			if len(want.UV) > 0 {
				uv := m.UVs[slices.IndexFunc(m.UVs, func(u blend.UVMap) bool { return u.Name == "UVMap" })].Data
				if len(uv) != len(want.UV) {
					t.Fatalf("%d UVs, want %d", len(uv), len(want.UV))
				}
				for i, w := range want.UV {
					if !near(uv[i][:], w[:]) {
						t.Fatalf("corner %d UV %v, want %v", i, uv[i], w)
					}
				}
			}
			if len(want.Col) > 0 {
				col := m.Colors[slices.IndexFunc(m.Colors, func(c blend.ColorAttribute) bool { return c.Name == "Col" })].Data
				if len(col) != len(want.Col) {
					t.Fatalf("%d colours, want %d", len(col), len(want.Col))
				}
				for i, w := range want.Col {
					if !near(col[i][:], w[:]) {
						t.Fatalf("vertex %d colour %v, want %v", i, col[i], w)
					}
				}
			}
			g1 := slices.Index(m.VertexGroups, "G1")
			if g1 < 0 {
				g1 = slices.Index(o.VertexGroups, "G1")
			}
			for v, w := range want.G1 {
				got := -1.0
				if v < len(m.Weights) {
					for _, x := range m.Weights[v] {
						if x.Group == g1 {
							got = float64(x.Weight)
						}
					}
				}
				if !near([]float32{float32(got)}, []float64{w}) {
					t.Fatalf("vertex %d weighs %g in G1, want %g", v, got, w)
				}
			}
			var sharp [][2]int32
			for i, s := range m.SharpEdges {
				if s {
					sharp = append(sharp, blend.EdgeKey(m.Edges[i][0], m.Edges[i][1]))
				}
			}
			slices.SortFunc(sharp, func(a, b [2]int32) int { return cmp.Or(cmp.Compare(a[0], b[0]), cmp.Compare(a[1], b[1])) })
			if !slices.Equal(sharp, want.Sharp) {
				t.Errorf("sharp edges %v, want %v", sharp, want.Sharp)
			}
			if len(m.Edges) != want.Edges {
				t.Errorf("%d edges, want %d", len(m.Edges), want.Edges)
			}
		})
	}
	if seen != len(golden) {
		t.Errorf("the fixture has %d of the golden's %d objects", seen, len(golden))
	}
}

// evaluateWithCaps is evaluate with each modifier's Evaluate set, as the importer sets it, so an Array modifier's caps come with their own modifiers.
func evaluateWithCaps(o *blend.Object) (*blend.Mesh, error) {
	m := o.Mesh
	for _, md := range o.Modifiers {
		f := Modifiers[md.Kind]
		if f == nil {
			f = blend.Modifiers[md.Kind]
		}
		if f == nil {
			return nil, &unevaluated{md.Kind}
		}
		md.Evaluate = func(c *blend.Object) *blend.Mesh {
			if c == o {
				return nil
			}
			cm, err := evaluateWithCaps(c)
			if err != nil {
				return nil
			}
			return cm
		}
		var err error
		if m, err = f(o, m, md); err != nil {
			return nil, err
		}
	}
	return m, nil
}

func near[T float32 | float64](got []T, want []float64) bool {
	for i := range want {
		if d := float64(got[i]) - want[i]; d > 1e-5 || d < -1e-5 {
			return false
		}
	}
	return true
}
