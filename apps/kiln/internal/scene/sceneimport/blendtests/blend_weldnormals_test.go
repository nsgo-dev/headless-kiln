package blendtests

import (
	"fmt"
	"os"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneimport"
)

// TestConvertBlendWeldsNormalsAsBlender converts the weld normal fixture (testdata/gen/make_weldnormals_fixtures.py), whose vertices Blender's glTF exporter splits or keeps whole by a rounding step of their fans' normals, and holds the vertices kiln welds to Blender's export: as many at each position of each mesh. A normal computed a rounding step away from Blender's splits a vertex Blender keeps whole or joins two it splits.
func TestConvertBlendWeldsNormalsAsBlender(t *testing.T) {
	const dir = "../testdata/"
	data, err := os.ReadFile(dir + "weldnormals_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	glb, rep, err := sceneimport.ConvertBlend(data, os.DirFS(dir), ".", sceneimport.BlendOptions{})
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range rep.Dropped {
		t.Errorf("reported %s %s: %s", d.Kind, d.Target, d.Detail)
	}
	wantData, err := os.ReadFile(dir + "weldnormals_b52.glb")
	if err != nil {
		t.Fatal(err)
	}
	got, want := weldCounts(t, glb), weldCounts(t, wantData)
	for _, name := range []string{"Tris", "Quads"} {
		g, w := got[name], want[name]
		if len(w) == 0 {
			t.Fatalf("%s: Blender's export has no vertices", name)
		}
		var n, wn, off int
		for p, c := range w {
			wn += c
			if g[p] != c {
				if off++; off <= 5 {
					t.Errorf("%s: %d vertices at %s, Blender's %d", name, g[p], p, c)
				}
			}
		}
		for p, c := range g {
			n += c
			if _, ok := w[p]; !ok {
				t.Errorf("%s: %d vertices at %s, where Blender has none", name, c, p)
			}
		}
		if n != wn || off > 0 {
			t.Errorf("%s: %d vertices, Blender's %d, a different number at %d of %d positions", name, n, wn, off, len(w))
		}
	}
}

// weldCounts returns, for each mesh node, how many vertices of its primitives lie at each position.
func weldCounts(t *testing.T, data []byte) map[string]map[string]int {
	t.Helper()
	doc, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]map[string]int{}
	for _, n := range doc.Nodes {
		if n.Mesh < 0 {
			continue
		}
		counts := map[string]int{}
		for _, p := range doc.Meshes[n.Mesh].Primitives {
			for _, v := range p.Positions {
				counts[fmt.Sprintf("%.5f,%.5f,%.5f", v.X, v.Y, v.Z)]++
			}
		}
		out[n.Name] = counts
	}
	return out
}
