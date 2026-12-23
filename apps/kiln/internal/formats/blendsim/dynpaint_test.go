package blendsim

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// TestDynamicPaintMatchesBlender evaluates the canvases of testdata/dynpaint_b52.blend, vertex surfaces of every type baked to disk, at frames before, inside and after their caches, and holds them to what Blender shows: positions within 1e-4, the colours of every colour attribute within 1e-4 and the weights in the vertex group dp_weight within 1e-5. An image sequence surface and the brushes leave the mesh as it is, and an unbaked surface is an error.
func TestDynamicPaintMatchesBlender(t *testing.T) {
	data, err := os.ReadFile("testdata/dynpaint_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	open := func(p string) ([]byte, error) {
		return os.ReadFile(filepath.Join("testdata", strings.TrimPrefix(p, "//")))
	}
	sc, err := blend.ReadOptions(data, blend.Options{Open: open, FileName: "dynpaint_b52.blend"})
	if err != nil {
		t.Fatal(err)
	}
	js, err := os.ReadFile("testdata/dynpaint_b52.json")
	if err != nil {
		t.Fatal(err)
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(js, &raw); err != nil {
		t.Fatal(err)
	}
	var unsupported, unchanged []string
	if err := json.Unmarshal(raw["unsupported"], &unsupported); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw["unchanged"], &unchanged); err != nil {
		t.Fatal(err)
	}
	for _, name := range unsupported {
		o := object(t, sc, name)
		if _, err := Modifiers["dynamicpaint"](o, o.Mesh, o.Modifiers[0]); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	frames := 0
	for key, v := range raw {
		frame, err := strconv.ParseFloat(key, 64)
		if err != nil {
			continue
		}
		frames++
		var obs map[string]map[string]json.RawMessage
		if err := json.Unmarshal(v, &obs); err != nil {
			t.Fatal(err)
		}
		for name, rec := range obs {
			o := object(t, sc, name)
			md := o.Modifiers[0]
			at := *sc
			at.Frame = frame
			md.Scene = &at
			m, err := Modifiers[md.Kind](o, o.Mesh, md)
			if err != nil {
				t.Fatalf("frame %s %s: %v", key, name, err)
			}
			if slices.Contains(unchanged, name) && m != o.Mesh {
				t.Errorf("frame %s %s: the mesh changed", key, name)
			}
			for field, val := range rec {
				var want [][]float64
				if field == "weight" {
					var ws []float64
					if err := json.Unmarshal(val, &ws); err != nil {
						t.Fatal(err)
					}
					g := slices.Index(o.VertexGroups, "dp_weight")
					for i, w := range ws {
						got := 0.0
						for _, x := range m.Weights[i] {
							if x.Group == g {
								got = float64(x.Weight)
							}
						}
						if math.Abs(got-w) > 1e-5 {
							t.Fatalf("frame %s %s: vertex %d weighs %v, Blender %v", key, name, i, got, w)
						}
					}
					continue
				}
				if err := json.Unmarshal(val, &want); err != nil {
					t.Fatal(err)
				}
				var got func(i int) []float32
				switch {
				case field == "positions":
					got = func(i int) []float32 { return m.Positions[i][:] }
				case strings.HasPrefix(field, "color."):
					k := slices.IndexFunc(m.Colors, func(c blend.ColorAttribute) bool { return c.Name == strings.TrimPrefix(field, "color.") })
					if k < 0 || len(m.Colors[k].Data) != len(want) {
						t.Fatalf("frame %s %s: no %s of %d elements", key, name, field, len(want))
					}
					got = func(i int) []float32 { return m.Colors[k].Data[i][:] }
				default:
					t.Fatalf("unknown field %s", field)
				}
				for i, w := range want {
					g := got(i)
					for k := range w {
						if math.Abs(float64(g[k])-w[k]) > 1e-4 {
							t.Fatalf("frame %s %s: %s %d is %v, Blender %v", key, name, field, i, g, w)
						}
					}
				}
			}
		}
	}
	if frames != 4 {
		t.Fatalf("%d frames, want 4", frames)
	}
}
