package blendmod

import (
	"encoding/json"
	"math"
	"os"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// TestWeightedNormalFlatFaces runs the Weighted Normal modifiers of testdata/gen/make_weightednormal_fixtures.py, on a box shaded flat and one with every other face flat, in each weighting mode, with and without Keep Sharp, ranking the faces or not, and holds every corner normal to Blender 5.2's within 0.1 degree.
func TestWeightedNormalFlatFaces(t *testing.T) {
	data, err := os.ReadFile("testdata/weightednormal_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	sc, err := blend.Read(data)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile("testdata/weightednormal_b52.json")
	if err != nil {
		t.Fatal(err)
	}
	var golden struct {
		CornerNormals map[string][][3]float64 `json:"cornerNormals"`
	}
	if err := json.Unmarshal(raw, &golden); err != nil {
		t.Fatal(err)
	}
	seen := 0
	for _, o := range sc.Objects {
		want, ok := golden.CornerNormals[o.Name]
		if !ok || o.Mesh == nil {
			continue
		}
		seen++
		t.Run(o.Name, func(t *testing.T) {
			m, err := evaluate(o)
			if err != nil {
				t.Fatal(err)
			}
			got := m.CornerNormals(sc.Version)
			if len(got) != len(want) {
				t.Fatalf("%d corner normals, Blender %d", len(got), len(want))
			}
			worst, at := 0.0, 0
			for c, w := range want {
				g := [3]float64{float64(got[c][0]), float64(got[c][1]), float64(got[c][2])}
				lg := math.Sqrt(g[0]*g[0] + g[1]*g[1] + g[2]*g[2])
				lw := math.Sqrt(w[0]*w[0] + w[1]*w[1] + w[2]*w[2])
				cos := (g[0]*w[0] + g[1]*w[1] + g[2]*w[2]) / (lg * lw)
				if d := math.Acos(min(1, max(-1, cos))) * 180 / math.Pi; d > worst {
					worst, at = d, c
				}
			}
			if worst > 0.1 {
				t.Errorf("corner %d normal %.4f is %.3f degrees from Blender's %v", at, got[at], worst, want[at])
			}
		})
	}
	if seen != len(golden.CornerNormals) {
		t.Errorf("the fixture has %d of the %d objects Blender recorded", seen, len(golden.CornerNormals))
	}
}
