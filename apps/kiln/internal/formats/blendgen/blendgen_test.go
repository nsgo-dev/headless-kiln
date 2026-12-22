package blendgen

import (
	"encoding/json"
	"math"
	"os"
	"path"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// genGolden is what testdata/gen/make_fixtures.py records of each mesh Blender 5.2 evaluates at frame 4.5: its element counts, positions, faces and first UV map, in element order.
type genGolden map[string]struct {
	Vertices, Edges, Faces int
	Positions              [][3]float64
	Polygons               [][]int32
	UV                     [][2]float64
}

// countsOnly are the objects whose elements kiln picks or places differently from Blender by design: a randomized build keeps as many faces but other ones, and kiln's ocean has Blender's grid but its own waves.
var countsOnly = map[string]bool{"BuildRandom": true, "OceanWaves": true}

// TestModifiersMatchBlender evaluates every object of the fixture, reading its caches from testdata, and holds its element counts to Blender's exactly and its positions (within 1e-4), faces and UVs (within 1e-5) in element order, but for countsOnly.
func TestModifiersMatchBlender(t *testing.T) {
	raw, err := os.ReadFile("testdata/gen_b52.json")
	if err != nil {
		t.Fatal(err)
	}
	var want genGolden
	if err := json.Unmarshal(raw, &want); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile("testdata/gen_b52.blend")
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
			for i, p := range m.Positions {
				if math.Abs(float64(p[0])-w.Positions[i][0]) > 1e-4 || math.Abs(float64(p[1])-w.Positions[i][1]) > 1e-4 || math.Abs(float64(p[2])-w.Positions[i][2]) > 1e-4 {
					t.Fatalf("vertex %d at %v, want %v", i, p, w.Positions[i])
				}
			}
			for f := range m.Faces() {
				a, b := m.Face(f)
				if !slices.Equal(m.CornerVerts[a:b], w.Polygons[f]) {
					t.Fatalf("face %d is %v, want %v", f, m.CornerVerts[a:b], w.Polygons[f])
				}
			}
			if w.UV != nil {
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
