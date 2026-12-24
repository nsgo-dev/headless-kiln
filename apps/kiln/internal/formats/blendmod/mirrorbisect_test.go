package blendmod

import (
	"compress/gzip"
	"encoding/json"
	"math"
	"os"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// mirrorBisectGolden is what testdata/gen/make_mirror_bisect.py records of each mesh Blender 5.2 runs through a Mirror modifier that bisects.
type mirrorBisectGolden struct {
	Vertices, Edges, Faces int
	Positions              [][3]float64
	Polygons               [][]int32
	EdgeVerts              [][2]int32
	Sharp                  []bool
	Materials              []int32
	Smooth                 []bool
	// UV, Col and BCol are the UV map, float colour and byte colour of each face's corners, PCol each vertex's float colour and Weights its weight in each vertex group it is in.
	UV      [][][2]float64
	Col     [][][4]float64
	BCol    [][][4]float64
	PCol    [][4]float64
	Weights []map[string]float64
}

// TestMirrorBisectMatchesBlender holds the Mirror modifier's bisect to the meshes Blender evaluates: the counts exactly, each vertex within 1e-4 of Blender's at the same index with its colour and weights, the same edges with their sharp marks, and each face one of Blender's through the same vertices in the same turn, whatever corner it starts at, with its material slot, shading and its corners' UVs and colours.
func TestMirrorBisectMatchesBlender(t *testing.T) {
	f, err := os.Open("testdata/mirrorbisect_b52.json.gz")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	zr, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	var golden map[string]mirrorBisectGolden
	if err := json.NewDecoder(zr).Decode(&golden); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile("testdata/mirrorbisect_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	sc, err := blend.Read(data)
	if err != nil {
		t.Fatal(err)
	}
	seen := 0
	for _, o := range sc.Objects {
		w, ok := golden[o.Name]
		if !ok {
			continue
		}
		seen++
		t.Run(o.Name, func(t *testing.T) {
			m, err := evaluate(o)
			if err != nil {
				t.Fatal(err)
			}
			if len(m.Positions) != w.Vertices || len(m.Edges) != w.Edges || m.Faces() != w.Faces {
				t.Fatalf("got %d vertices, %d edges and %d faces, want %d, %d and %d", len(m.Positions), len(m.Edges), m.Faces(), w.Vertices, w.Edges, w.Faces)
			}
			checkBisectVertices(t, o, m, w)
			edges := map[[2]int32]bool{}
			for e, ev := range w.EdgeVerts {
				edges[bisectEdgeKey(ev[0], ev[1])] = w.Sharp[e]
			}
			for e, ev := range m.Edges {
				sharp, ok := edges[bisectEdgeKey(ev[0], ev[1])]
				if !ok {
					t.Errorf("edge %v is not one of Blender's", ev)
				} else if got := m.SharpEdges != nil && m.SharpEdges[e]; got != sharp {
					t.Errorf("edge %v sharp %v, want %v", ev, got, sharp)
				}
			}
			checkBisectFaces(t, m, w)
		})
	}
	if seen != len(golden) {
		t.Errorf("found %d of the %d objects", seen, len(golden))
	}
}

// checkBisectVertices compares each vertex's position, colour and weights with Blender's at the same index.
func checkBisectVertices(t *testing.T, o *blend.Object, m *blend.Mesh, w mirrorBisectGolden) {
	t.Helper()
	pcol := slices.IndexFunc(m.Colors, func(c blend.ColorAttribute) bool { return c.Name == "PCol" })
	if pcol < 0 || m.Colors[pcol].Corner {
		t.Fatal("no vertex colour PCol")
	}
	groups := m.VertexGroups
	if len(groups) == 0 {
		groups = o.VertexGroups
	}
	for v, p := range m.Positions {
		if d := bisectDist(p[:], w.Positions[v][:]); d > 1e-4 {
			t.Errorf("vertex %d at %v, want %v", v, p, w.Positions[v])
			continue
		}
		if d := bisectDist(m.Colors[pcol].Data[v][:], w.PCol[v][:]); d > 1e-5 {
			t.Errorf("vertex %d has colour %v, want %v", v, m.Colors[pcol].Data[v], w.PCol[v])
		}
		got := map[string]float64{}
		if v < len(m.Weights) {
			for _, x := range m.Weights[v] {
				got[groups[x.Group]] = float64(x.Weight)
			}
		}
		for g, x := range w.Weights[v] {
			if math.Abs(got[g]-x) > 1e-5 {
				t.Errorf("vertex %d weighs %v in %s, want %v", v, got[g], g, x)
			}
		}
		for g, x := range got {
			if _, ok := w.Weights[v][g]; !ok && x != 0 {
				t.Errorf("vertex %d weighs %v in %s, which Blender leaves it out of", v, x, g)
			}
		}
	}
}

// checkBisectFaces finds each of kiln's faces among Blender's by its vertices in turn and compares its slot, shading and corners.
func checkBisectFaces(t *testing.T, m *blend.Mesh, w mirrorBisectGolden) {
	t.Helper()
	want := map[string]int{}
	for i, p := range w.Polygons {
		want[bisectCycleKey(p)] = i
	}
	col := slices.IndexFunc(m.Colors, func(c blend.ColorAttribute) bool { return c.Name == "Col" })
	bcol := slices.IndexFunc(m.Colors, func(c blend.ColorAttribute) bool { return c.Name == "BCol" })
	if len(m.UVs) == 0 || col < 0 || bcol < 0 {
		t.Fatal("missing the UV map or the corner colours")
	}
	used := map[int]bool{}
	for f := range m.Faces() {
		lo, hi := m.Face(f)
		vs := m.CornerVerts[lo:hi]
		i, ok := want[bisectCycleKey(vs)]
		if !ok || used[i] {
			t.Errorf("face %v is not one of Blender's", vs)
			continue
		}
		used[i] = true
		if got := int32(0); m.MaterialIndex != nil {
			got = m.MaterialIndex[f]
			if got != w.Materials[i] {
				t.Errorf("face %v has material %d, want %d", vs, got, w.Materials[i])
			}
		}
		if smooth := m.SharpFaces == nil || !m.SharpFaces[f]; smooth != w.Smooth[i] {
			t.Errorf("face %v smooth %v, want %v", vs, smooth, w.Smooth[i])
		}
		// shift is where Blender's face starts in kiln's.
		shift := slices.Index(vs, w.Polygons[i][0])
		for k := range vs {
			c := lo + (shift+k)%len(vs)
			if d := bisectDist(m.UVs[0].Data[c][:], w.UV[i][k][:]); d > 1e-4 {
				t.Errorf("face %v corner %d has UV %v, want %v", vs, k, m.UVs[0].Data[c], w.UV[i][k])
			}
			if d := bisectDist(m.Colors[col].Data[c][:], w.Col[i][k][:]); d > 1e-5 {
				t.Errorf("face %v corner %d has colour %v, want %v", vs, k, m.Colors[col].Data[c], w.Col[i][k])
			}
			// Byte colours within one step of their sRGB bytes.
			for j := range 4 {
				got, want := float64(m.Colors[bcol].Data[c][j]), w.BCol[i][k][j]
				if j < 3 {
					got, want = bisectSRGB(got), bisectSRGB(want)
				}
				if math.Abs(got-want) > 1.01/255 {
					t.Errorf("face %v corner %d has byte colour %v, want %v", vs, k, m.Colors[bcol].Data[c], w.BCol[i][k])
					break
				}
			}
		}
	}
}

// bisectCycleKey names a face by its vertices in turn from its lowest.
func bisectCycleKey(vs []int32) string {
	k := slices.Index(vs, slices.Min(vs))
	b, _ := json.Marshal(append(slices.Clone(vs[k:]), vs[:k]...))
	return string(b)
}

func bisectEdgeKey(a, b int32) [2]int32 {
	if a > b {
		a, b = b, a
	}
	return [2]int32{a, b}
}

func bisectDist[T float32 | float64](a []T, b []float64) float64 {
	s := 0.0
	for i := range b {
		d := float64(a[i]) - b[i]
		s += d * d
	}
	return math.Sqrt(s)
}

func bisectSRGB(x float64) float64 {
	if x < 0.0031308 {
		return 12.92 * x
	}
	return 1.055*math.Pow(x, 1/2.4) - 0.055
}
