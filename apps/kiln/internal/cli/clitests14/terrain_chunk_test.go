package clitests14

import (
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

// TestTerrainKeepsChunks holds kiln terrain to the meshes kiln gen mesh terrain wrote before it was merged into it. Each file in testdata/terrain is the old command's output for the call that the terrain flags below map.
func TestTerrainKeepsChunks(t *testing.T) {
	const defaults = " -size 20 -height 5 -resolution 7 -octaves 5 -seed 1 -uv-scale 4 -vertex-colors biome"
	for _, tc := range []struct{ golden, args string }{
		{"hills", "-style rolling-hills" + defaults},
		{"mountains", "-style ridges" + defaults},
		{"canyon", "-style terraced-valley" + defaults},
		{"island", "-style round-island" + defaults},
		{"dunes", "-style long-dunes" + defaults},
		{"crater", "-style crater" + defaults},
		{"plain", "-style ridges -size 20 -height 5 -resolution 7 -octaves 5 -seed 1 -uv-scale 4 -vertex-colors none"},
		{"chunk", "-style crater -size 12x30 -height 4 -resolution 7 -scale 1.75 -octaves 3 -seed 9 -skirt 2 -skirt-flat -uv-scale 3 -vertex-colors biome"},
	} {
		t.Run(tc.golden, func(t *testing.T) {
			want := readTerrainMesh(t, filepath.Join("clitests14", "testdata", "terrain", tc.golden+".glb"))
			out := filepath.Join(t.TempDir(), "terrain.glb")
			args := append([]string{"terrain", "-o", out}, strings.Fields(tc.args)...)
			if code, _, stderr := clitest1.RunCapture(t, args...); code != clicore.ExitOK {
				t.Fatalf("exit %d\n%s", code, stderr)
			}
			got := readTerrainMesh(t, out)
			if !slices.Equal(got.indices, want.indices) {
				t.Errorf("the triangles differ:\n%v, want\n%v", got.indices, want.indices)
			}
			for name, w := range want.attributes {
				g := got.attributes[name]
				if len(g) != len(w) {
					t.Errorf("%s has %d values, want %d", name, len(g), len(w))
					continue
				}
				for i := range w {
					if math.Abs(float64(g[i]-w[i])) > 1e-5 {
						t.Errorf("%s value %d is %v, want %v", name, i, g[i], w[i])
						break
					}
				}
			}
			if _, ok := want.attributes["COLOR_0"]; !ok && got.attributes["COLOR_0"] != nil {
				t.Error("COLOR_0 is written with -vertex-colors none")
			}
		})
	}
}

type terrainMesh struct {
	attributes map[string][]float32
	indices    []uint32
}

func readTerrainMesh(t *testing.T, path string) terrainMesh {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatal(err)
	}
	prim := doc.Meshes[0].Primitives[0]
	m := terrainMesh{attributes: map[string][]float32{}}
	for _, name := range []string{"POSITION", "NORMAL"} {
		vs, err := doc.ReadVec3(prim.Attributes[name])
		if err != nil {
			t.Fatal(err)
		}
		for _, v := range vs {
			m.attributes[name] = append(m.attributes[name], v.X, v.Y, v.Z)
		}
	}
	uvs, err := doc.ReadVec2(prim.Attributes["TEXCOORD_0"])
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range uvs {
		m.attributes["TEXCOORD_0"] = append(m.attributes["TEXCOORD_0"], v.X, v.Y)
	}
	if color, ok := prim.Attributes["COLOR_0"]; ok {
		cs, err := doc.ReadVec4(color)
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range cs {
			m.attributes["COLOR_0"] = append(m.attributes["COLOR_0"], c.X, c.Y, c.Z, c.W)
		}
	}
	m.indices = prim.Indices
	return m
}
