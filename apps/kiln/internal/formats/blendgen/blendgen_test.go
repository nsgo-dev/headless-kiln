package blendgen

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"io"
	"math"
	"os"
	"path"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// genGolden is what the scripts in testdata/gen record of each mesh Blender 5.2 evaluates: its element counts, positions, faces and first UV map, for testdata/gen/make_topology.py and make_solidify.py its edges, flat faces, material slots and edge creases, in element order, and for make_solidify.py each vertex's weight in the vertex groups Groups names.
type genGolden map[string]struct {
	Vertices, Edges, Faces int
	Positions              [][3]float64
	Polygons               [][]int32
	UV                     [][2]float64
	Edgelist               [][2]int32
	Flat                   []bool
	Material               []int32
	Crease                 []float32
	Groups                 map[string][]float64
}

// countsOnly are the objects whose elements kiln picks or places differently from Blender by design: a randomized build keeps as many faces but other ones, and kiln's ocean has Blender's grid but its own waves.
var countsOnly = map[string]bool{"BuildRandom": true, "OceanWaves": true}

// windingFree are the objects whose faces kiln may wind the other way round than Blender's: Calc Order's choice of direction is kiln's own.
var windingFree = map[string]bool{"ScrewCalcChain": true, "ScrewCalcLoop": true}

// nearPositions are the objects whose positions kiln holds to Blender's only within a distance: Angle Clamp's factor on strongly warped quads, and Complex mode's Constraints thickness where a vertex's face planes meet at a shallow angle and Blender's point is not the least-squares one.
var nearPositions = map[string]float64{"SolidAngleClampTent": 0.005, "ComplexSteep": 0.001, "ComplexSphere": 0.001, "ComplexMonkey": 0.06}

// TestModifiersMatchBlender evaluates every object of the fixtures, reading their caches from testdata, and holds its element counts to Blender's exactly and its positions (within 1e-4, or nearPositions), faces, edges, UVs (within 1e-5), flat faces, material slots and edge creases in element order, but for countsOnly and the winding of windingFree.
func TestModifiersMatchBlender(t *testing.T) {
	for _, name := range []string{"gen_b52", "topo_b52", "solid_b52"} {
		t.Run(name, func(t *testing.T) { matchFixture(t, name) })
	}
}

func matchFixture(t *testing.T, name string) {
	raw, err := os.ReadFile("testdata/" + name + ".json")
	if os.IsNotExist(err) {
		raw, err = readGzip("testdata/" + name + ".json.gz")
	}
	if err != nil {
		t.Fatal(err)
	}
	var want genGolden
	if err := json.Unmarshal(raw, &want); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile("testdata/" + name + ".blend")
	if err != nil {
		t.Fatal(err)
	}
	sc, err := blend.ReadOptions(data, blend.Options{Open: func(p string) ([]byte, error) {
		return os.ReadFile(path.Join("testdata", strings.TrimPrefix(p, "//")))
	}})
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
				f := Modifiers[md.Kind]
				if f == nil {
					t.Fatalf("modifier %s has no evaluator", md.Kind)
				}
				if m, err = f(o, m, md); err != nil {
					t.Fatal(err)
				}
			}
			edges := len(m.Edges)
			if o.Name == "BuildRandom" {
				// Its faces are others than Blender's, so only their count holds.
				if m.Faces() != w.Faces {
					t.Fatalf("got %d faces, want %d", m.Faces(), w.Faces)
				}
				return
			}
			if len(m.Positions) != w.Vertices || edges != w.Edges || m.Faces() != w.Faces {
				t.Fatalf("got %d vertices, %d edges and %d faces, want %d, %d and %d", len(m.Positions), edges, m.Faces(), w.Vertices, w.Edges, w.Faces)
			}
			if countsOnly[o.Name] {
				return
			}
			tol := 1e-4
			if near, ok := nearPositions[o.Name]; ok {
				tol = near
			}
			for i, p := range m.Positions {
				if math.Abs(float64(p[0])-w.Positions[i][0]) > tol || math.Abs(float64(p[1])-w.Positions[i][1]) > tol || math.Abs(float64(p[2])-w.Positions[i][2]) > tol {
					t.Fatalf("vertex %d at %v, want %v", i, p, w.Positions[i])
				}
			}
			for f := range m.Faces() {
				a, b := m.Face(f)
				if got := m.CornerVerts[a:b]; !slices.Equal(got, w.Polygons[f]) && !(windingFree[o.Name] && sameLoop(got, w.Polygons[f])) {
					t.Fatalf("face %d is %v, want %v", f, got, w.Polygons[f])
				}
			}
			for e, ev := range w.Edgelist {
				if got := m.Edges[e]; got != ev && !(windingFree[o.Name] && got == [2]int32{ev[1], ev[0]}) {
					t.Fatalf("edge %d is %v, want %v", e, got, ev)
				}
			}
			for f, flat := range w.Flat {
				if got := at(m.SharpFaces, f); got != flat {
					t.Fatalf("face %d flat %v, want %v", f, got, flat)
				}
			}
			for f, mat := range w.Material {
				if got := at(m.MaterialIndex, f); got != mat {
					t.Fatalf("face %d material %d, want %d", f, got, mat)
				}
			}
			for e, c := range w.Crease {
				if got := at(m.EdgeCrease, e); math.Abs(float64(got-c)) > 1e-5 {
					t.Fatalf("edge %d crease %v, want %v", e, got, c)
				}
			}
			for name, ws := range w.Groups {
				g := slices.Index(o.VertexGroups, name)
				for i, want := range ws {
					got := 0.0
					if i < len(m.Weights) {
						for _, x := range m.Weights[i] {
							if x.Group == g {
								got = float64(x.Weight)
							}
						}
					}
					if math.Abs(got-want) > 1e-5 {
						t.Fatalf("vertex %d weighs %v in %s, want %v", i, got, name, want)
					}
				}
			}
			if w.UV != nil && !windingFree[o.Name] {
				if len(m.UVs) == 0 {
					t.Fatal("no UV map")
				}
				for c, uv := range w.UV {
					if got := m.UVs[0].Data[c]; math.Abs(float64(got[0])-uv[0]) > 1e-5 || math.Abs(float64(got[1])-uv[1]) > 1e-5 {
						t.Fatalf("corner %d UV %v, want %v", c, got, uv)
					}
				}
			}
		})
	}
	if seen != len(want) {
		t.Errorf("the fixture has %d of the %d objects golden records", seen, len(want))
	}
}

// readGzip reads the gzip-compressed file name.
func readGzip(name string) ([]byte, error) {
	data, err := os.ReadFile(name)
	if err != nil {
		return nil, err
	}
	zr, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	return io.ReadAll(zr)
}

// sameLoop reports whether a and b are the same face, wound either way round.
func sameLoop(a, b []int32) bool {
	if len(a) != len(b) {
		return false
	}
	r := slices.Clone(b)
	slices.Reverse(r)
	for s := range a {
		rot := append(slices.Clone(a[s:]), a[:s]...)
		if slices.Equal(rot, b) || slices.Equal(rot, r) {
			return true
		}
	}
	return false
}

// at is s[i], or the zero value past the end of s, as a mesh without an attribute holds it.
func at[T any](s []T, i int) T {
	var zero T
	if i < len(s) {
		return s[i]
	}
	return zero
}
