package blend

import (
	"compress/gzip"
	"encoding/json"
	"math"
	"os"
	"slices"
	"testing"
)

// attrDataGolden is what testdata/gen/make_attrdata_fixtures.py records from Blender 5.2: for each object with a modifier, its evaluated weights and, when it takes data from another mesh, the data it takes, all in element order; and the corners of the triangles Blender draws the Ngons object's faces with.
type attrDataGolden struct {
	Objects map[string]struct {
		Weights     []map[string]float64    `json:"weights"`
		Normals     [][3]float64            `json:"normals"`
		UVs         map[string][][2]float64 `json:"uvs"`
		Colors      map[string][][4]float64 `json:"colors"`
		Flat        []bool                  `json:"flat"`
		Seams       []bool                  `json:"seams"`
		Crease      []float64               `json:"crease_edge"`
		Bevel       []float64               `json:"bevel_weight_edge"`
		VertexBevel []float64               `json:"bevel_weight_vert"`
		Sharp       []bool                  `json:"sharp_edge"`
	} `json:"objects"`
	NgonTriangles [][3]int32 `json:"ngonTriangles"`
}

func readAttrDataGolden(t *testing.T) attrDataGolden {
	t.Helper()
	data, err := os.ReadFile("testdata/attrs/attrdata_b52.json")
	if err != nil {
		t.Fatal(err)
	}
	var g attrDataGolden
	if err := json.Unmarshal(data, &g); err != nil {
		t.Fatal(err)
	}
	return g
}

// TestAttributeDataMatchesBlender evaluates every object of the attribute data fixture, whose Vertex Weight modifiers are masked by procedural textures or mix inverted groups and whose Data Transfer modifiers take data by each mapping, layer selection and mix mode, and holds weights to Blender's within 1e-5, normals within 1e-3, UVs, colours and edge and vertex values within 1e-5, and flat faces, seams and sharp edges exactly.
func TestAttributeDataMatchesBlender(t *testing.T) {
	g := readAttrDataGolden(t)
	sc := readFixture(t, "attrs/attrdata_b52")
	byName := map[string]*Object{}
	for _, o := range sc.Objects {
		byName[o.Name] = o
	}
	for name, w := range g.Objects {
		t.Run(name, func(t *testing.T) {
			o := byName[name]
			if o == nil {
				t.Fatal("object missing")
			}
			m, err := evaluate(o)
			if err != nil {
				t.Fatal(err)
			}
			groups := o.VertexGroups
			if len(m.VertexGroups) > 0 {
				groups = m.VertexGroups
			}
			if len(m.Positions) != len(w.Weights) {
				t.Fatalf("got %d vertices, want %d", len(m.Positions), len(w.Weights))
			}
			for v, want := range w.Weights {
				got := map[string]float64{}
				if v < len(m.Weights) {
					for _, x := range m.Weights[v] {
						got[groups[x.Group]] = float64(x.Weight)
					}
				}
				if !sameWeights(got, want, 1e-5) {
					t.Errorf("vertex %d weighs %v, want %v", v, got, want)
					break
				}
			}
			if w.Normals != nil {
				normals := m.CornerNormals(m.version)
				for c, n := range w.Normals {
					if !near3(f64(normals[c]), n, 1e-3) {
						t.Errorf("corner %d normal %v, want %v", c, normals[c], n)
						break
					}
				}
			}
			for uvName, want := range w.UVs {
				i := slices.IndexFunc(m.UVs, func(u UVMap) bool { return u.Name == uvName })
				if i < 0 {
					t.Fatalf("UV map %s missing", uvName)
				}
				for c, uv := range want {
					if got := m.UVs[i].Data[c]; !near(float64(got[0]), uv[0], 1e-5) || !near(float64(got[1]), uv[1], 1e-5) {
						t.Errorf("%s corner %d is %v, want %v", uvName, c, got, uv)
						break
					}
				}
			}
			for colName, want := range w.Colors {
				i := slices.IndexFunc(m.Colors, func(c ColorAttribute) bool { return c.Name == colName })
				if i < 0 {
					t.Fatalf("colour attribute %s missing", colName)
				}
				for k, col := range want {
					got := m.Colors[i].Data[k]
					if !nearAll([]float64{float64(got[0]), float64(got[1]), float64(got[2]), float64(got[3])}, col[:], 1e-5) {
						t.Errorf("%s element %d is %v, want %v", colName, k, got, col)
						break
					}
				}
			}
			checkBools(t, "flat faces", m.SharpFaces, w.Flat)
			checkBools(t, "seams", m.Seams, w.Seams)
			checkBools(t, "sharp edges", m.SharpEdges, w.Sharp)
			checkFloats(t, "edge creases", m.EdgeCrease, w.Crease)
			checkFloats(t, "edge bevel weights", m.EdgeBevelWeight, w.Bevel)
			checkFloats(t, "vertex bevel weights", m.VertexBevelWeight, w.VertexBevel)
		})
	}
}

// TestTransferCornersMatchBlender evaluates every object of the transfer corners fixture (../blendmod/testdata/gen/make_transfer_corners.py), which take UV maps, corner colours and custom normals from a source cut into UV islands by seams or loose parts, by each corner mapping, and by Nearest Corner and Best Matching Face Normal from smooth, flat and placed sources, and holds their UV maps, colours and normals to Blender's within 1e-4.
func TestTransferCornersMatchBlender(t *testing.T) {
	f, err := os.Open("../blendmod/testdata/transfercorners_b52.json.gz")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	zr, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	var g struct {
		Objects map[string]struct {
			UVs     map[string][][2]float64 `json:"uvs"`
			Colors  [][4]float64            `json:"colors"`
			Normals [][3]float64            `json:"normals"`
		} `json:"objects"`
	}
	if err := json.NewDecoder(zr).Decode(&g); err != nil {
		t.Fatal(err)
	}
	byName := map[string]*Object{}
	for _, o := range readFixture(t, "../../blendmod/testdata/transfercorners_b52").Objects {
		byName[o.Name] = o
	}
	if len(g.Objects) == 0 {
		t.Fatal("no objects recorded")
	}
	for name, w := range g.Objects {
		t.Run(name, func(t *testing.T) {
			o := byName[name]
			if o == nil {
				t.Fatal("object missing")
			}
			m, err := evaluate(o)
			if err != nil {
				t.Fatal(err)
			}
			for uvName, want := range w.UVs {
				i := slices.IndexFunc(m.UVs, func(u UVMap) bool { return u.Name == uvName })
				if i < 0 {
					t.Fatalf("UV map %s missing", uvName)
				}
				for c, uv := range want {
					if got := m.UVs[i].Data[c]; !near(float64(got[0]), uv[0], 1e-4) || !near(float64(got[1]), uv[1], 1e-4) {
						t.Errorf("%s corner %d is %v, want %v", uvName, c, got, uv)
						break
					}
				}
			}
			i := slices.IndexFunc(m.Colors, func(c ColorAttribute) bool { return c.Name == "Col" })
			if i < 0 {
				t.Fatal("colour attribute Col missing")
			}
			for c, want := range w.Colors {
				got := m.Colors[i].Data[c]
				if !nearAll([]float64{float64(got[0]), float64(got[1]), float64(got[2]), float64(got[3])}, want[:], 1e-4) {
					t.Errorf("colour of corner %d is %v, want %v", c, got, want)
					break
				}
			}
			if w.Normals != nil {
				normals := m.CornerNormals(m.version)
				for c, n := range w.Normals {
					if !near3(f64(normals[c]), n, 1e-4) {
						t.Errorf("corner %d normal %v, want %v", c, normals[c], n)
						break
					}
				}
			}
		})
	}
}

// ngonMisses is how many of the fixture's 60 star-shaped n-gons kiln draws with other triangles than Blender does.
const ngonMisses = 5

// TestNgonTrianglesMatchBlender checks that star-shaped n-gons, flat and bent, are drawn with the triangles Blender draws them with, listed in Blender's order, but for the known few whose ear order kiln's ear clipping does not reproduce.
func TestNgonTrianglesMatchBlender(t *testing.T) {
	g := readAttrDataGolden(t)
	var m *Mesh
	for _, o := range readFixture(t, "attrs/attrdata_b52").Objects {
		if o.Name == "Ngons" {
			m = o.Mesh
		}
	}
	if m == nil || len(g.NgonTriangles) == 0 {
		t.Fatal("Ngons missing")
	}
	want := make([][][3]int32, m.Faces())
	for _, tri := range g.NgonTriangles {
		f, _ := slices.BinarySearch(m.FaceOffsets, tri[0]+1)
		want[f-1] = append(want[f-1], tri)
	}
	misses := 0
	for f := range m.Faces() {
		got := m.Triangles(f)
		if !sameTriangles(got, want[f]) {
			misses++
			continue
		}
		// Hair particles number the triangles of an n-gon and their corners as Blender lists them.
		if !slices.Equal(got, want[f]) {
			t.Errorf("n-gon %d: triangles %v, want them in Blender's order %v", f, got, want[f])
		}
	}
	if misses > ngonMisses {
		t.Errorf("%d of %d n-gons are drawn with other triangles than Blender's, want at most %d", misses, m.Faces(), ngonMisses)
	}
}

// sameTriangles says whether two lists hold the same triangles, whatever the order of the triangles and of their corners.
func sameTriangles(a, b [][3]int32) bool {
	norm := func(ts [][3]int32) [][3]int32 {
		out := make([][3]int32, len(ts))
		for i, t := range ts {
			s := t[:]
			s = slices.Clone(s)
			slices.Sort(s)
			out[i] = [3]int32(s)
		}
		slices.SortFunc(out, func(x, y [3]int32) int { return slices.Compare(x[:], y[:]) })
		return out
	}
	return slices.Equal(norm(a), norm(b))
}

func sameWeights(got, want map[string]float64, tol float64) bool {
	if len(got) != len(want) {
		return false
	}
	for g, x := range want {
		if y, ok := got[g]; !ok || math.Abs(x-y) > tol {
			return false
		}
	}
	return true
}

func near3(a, b [3]float64, tol float64) bool {
	return near(a[0], b[0], tol) && near(a[1], b[1], tol) && near(a[2], b[2], tol)
}

// checkBools compares a mesh's flags, nil meaning all false, with Blender's when it recorded them.
func checkBools(t *testing.T, what string, got, want []bool) {
	t.Helper()
	for i, x := range want {
		if (i < len(got) && got[i]) != x {
			t.Errorf("%s: element %d is %v, want %v", what, i, !x, x)
			return
		}
	}
}

// checkFloats compares a mesh's values, nil meaning all zero, with Blender's within 1e-5 when it recorded them.
func checkFloats(t *testing.T, what string, got []float32, want []float64) {
	t.Helper()
	for i, x := range want {
		var y float64
		if i < len(got) {
			y = float64(got[i])
		}
		if !near(y, x, 1e-5) {
			t.Errorf("%s: element %d is %v, want %v", what, i, y, x)
			return
		}
	}
}

// TestRandomFalloff checks that the random falloff scales each weight by a number in [0, 1) that is the same on every evaluation and spread evenly over vertices, as Blender's is, though not Blender's own numbers.
func TestRandomFalloff(t *testing.T) {
	const n = 4000
	var sum float64
	for v := range n {
		r := vertexRandom("Grid", v)
		if r < 0 || r >= 1 || r != vertexRandom("Grid", v) {
			t.Fatalf("vertex %d draws %v", v, r)
		}
		if got, err := weightFalloff(weightRandom, 0.6, nil, r); err != nil || got != 0.6*r {
			t.Fatalf("random falloff of 0.6 by %v is %v, %v", r, got, err)
		}
		sum += r
	}
	if mean := sum / n; math.Abs(mean-0.5) > 0.02 {
		t.Errorf("mean draw %v, want about 0.5", mean)
	}
	if vertexRandom("Grid", 7) == vertexRandom("Other", 7) {
		t.Error("two objects draw the same number for a vertex")
	}
}
