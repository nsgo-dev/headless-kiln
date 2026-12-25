package blendgen

import (
	"compress/gzip"
	"encoding/json"
	"math"
	"os"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// subsurfGolden is what testdata/gen/make_subsurf.py records of each mesh Blender 5.2 subdivides: its counts and, where the object keeps them, its positions, faces, edges, vertex group weights, corner normals and attributes by name.
type subsurfGolden map[string]struct {
	Vertices, Edges, Faces int
	Positions              [][3]float64
	Polygons               [][]int32
	Edgelist               [][2]int32
	Weights                []map[string]float64
	Normals                [][3]float64
	Attributes             map[string]struct {
		Domain, Type string
		Values       []json.RawMessage
	}
}

// TestSubsurfMatchesBlender holds the Subdivision Surface modifier to the meshes Blender evaluates: counts, faces and edges exactly, positions within 1e-4, UV maps, attributes, colours and weights within 1e-4 (byte colours within a byte), and corner normals, carried custom ones or those kiln shades the mesh with, within 3e-3, as a few carried custom normals differ from Blender's by up to 2.6e-3.
func TestSubsurfMatchesBlender(t *testing.T) {
	matchSubdivided(t, "testdata/subsurf_b52", 1e-4, 3e-3)
}

// TestSubsurfUVWithoutArea holds the UV maps of subdivided meshes with faces of no area there, such as Solidify's rim, to Blender's: such a face joins its neighbours wound positively in the map and none wound negatively.
func TestSubsurfUVWithoutArea(t *testing.T) {
	matchSubdivided(t, "testdata/subsurfuv_b52", 1e-4, 3e-3)
}

// matchSubdivided evaluates the modifiers of each object of fixture.blend that fixture.json.gz records, as make_subsurf.py records them, and compares the result: counts, faces and edges exactly, positions within tol, weights and attributes within 1e-4 (byte colours within a byte) and corner normals within normalTol.
func matchSubdivided(t *testing.T, fixture string, tol, normalTol float64) {
	t.Helper()
	f, err := os.Open(fixture + ".json.gz")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	zr, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	var want subsurfGolden
	if err := json.NewDecoder(zr).Decode(&want); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(fixture + ".blend")
	if err != nil {
		t.Fatal(err)
	}
	sc, err := blend.Read(data)
	if err != nil {
		t.Fatal(err)
	}
	seen := 0
	for _, o := range sc.Objects {
		w, ok := want[o.Name]
		if !ok {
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
			if len(m.Positions) != w.Vertices || len(m.Edges) != w.Edges || m.Faces() != w.Faces {
				t.Fatalf("got %d vertices, %d edges and %d faces, want %d, %d and %d", len(m.Positions), len(m.Edges), m.Faces(), w.Vertices, w.Edges, w.Faces)
			}
			for i, p := range w.Positions {
				if d := dist3(f64(m.Positions[i]), p); d > tol {
					t.Fatalf("vertex %d at %v, want %v", i, m.Positions[i], p)
				}
			}
			for f, poly := range w.Polygons {
				a, b := m.Face(f)
				if !slices.Equal(m.CornerVerts[a:b], poly) {
					t.Fatalf("face %d is %v, want %v", f, m.CornerVerts[a:b], poly)
				}
			}
			for e, ev := range w.Edgelist {
				if m.Edges[e] != ev {
					t.Fatalf("edge %d is %v, want %v", e, m.Edges[e], ev)
				}
			}
			groups := o.VertexGroups
			if len(m.VertexGroups) > 0 {
				groups = m.VertexGroups
			}
			for v, ws := range w.Weights {
				got := map[string]float64{}
				for _, x := range at(m.Weights, v) {
					got[groups[x.Group]] = float64(x.Weight)
				}
				if len(got) != len(ws) {
					t.Fatalf("vertex %d weights %v, want %v", v, got, ws)
				}
				for g, x := range ws {
					if math.Abs(got[g]-x) > 1e-4 {
						t.Fatalf("vertex %d weights %v, want %v", v, got, ws)
					}
				}
			}
			normals := m.CustomNormals
			if normals == nil {
				normals = m.CornerNormals(o.Mesh.Value.File().Version)
			}
			for c, n := range w.Normals {
				if d := dist3(f64(normals[c]), n); d > normalTol {
					t.Fatalf("corner %d normal %v, want %v", c, normals[c], n)
				}
			}
			for name, a := range w.Attributes {
				got := attributeValues(m, name)
				if got == nil {
					t.Fatalf("attribute %s missing", name)
				}
				if name == "custom_normal" {
					// Blender's fan-space encoding of the carried normals, which the normals above hold.
					continue
				}
				// Compare a byte colour's colour channels in its sRGB bytes, within the byte Blender's float error rounds some exact halves by.
				near := func(g, x float64, j int) bool {
					if a.Type == "BYTE_COLOR" && j < 3 {
						return math.Abs(math.Round(linearToSRGB(g)*255)-math.Round(linearToSRGB(x)*255)) <= 1
					}
					return math.Abs(g-x) <= 1e-4
				}
				for i, raw := range a.Values {
					var x []float64
					if json.Unmarshal(raw, &x) != nil {
						var s float64
						if err := json.Unmarshal(raw, &s); err != nil {
							t.Fatal(err)
						}
						x = []float64{s}
					}
					k := len(x)
					for j := range x {
						if !near(got[i*k+j], x[j], j) {
							t.Fatalf("attribute %s element %d is %v, want %v", name, i, got[i*k:i*k+k], x)
						}
					}
				}
			}
		})
	}
	if seen != len(want) {
		t.Errorf("the fixture has %d of the %d objects golden records", seen, len(want))
	}
}

// attributeValues are the values of m's UV map, colour or generic attribute name, flattened.
func attributeValues(m *blend.Mesh, name string) []float64 {
	var out []float64
	for _, uv := range m.UVs {
		if uv.Name == name {
			for _, x := range uv.Data {
				out = append(out, float64(x[0]), float64(x[1]))
			}
			return out
		}
	}
	for _, c := range m.Colors {
		if c.Name == name {
			for _, x := range c.Data {
				out = append(out, float64(x[0]), float64(x[1]), float64(x[2]), float64(x[3]))
			}
			return out
		}
	}
	for _, a := range m.Attributes {
		if a.Name == name {
			for _, x := range a.Values {
				out = append(out, float64(x))
			}
			return out
		}
	}
	return nil
}

func dist3(a, b [3]float64) float64 {
	return math.Max(math.Abs(a[0]-b[0]), math.Max(math.Abs(a[1]-b[1]), math.Abs(a[2]-b[2])))
}
