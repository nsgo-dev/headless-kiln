package blendtests

import (
	"fmt"
	"math"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneimport"
)

// TestConvertBlendUVSetsMatchBlender converts the UV set fixture (testdata/gen/make_uvsets_fixtures.py) and holds each mesh's vertices, with every UV map they carry, to Blender's glTF export of it: the same vertices, split where any map splits them, and the same TEXCOORD sets. Blender writes the maps in their order and points textures at the render one; kiln writes the render map first, as TEXCOORD_0, and the others after it in their order, so Blender's sets are put in that order before they are compared.
func TestConvertBlendUVSetsMatchBlender(t *testing.T) {
	const dir = "../testdata/"
	data, err := os.ReadFile(dir + "uvsets_b52.blend")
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
	wantData, err := os.ReadFile(dir + "uvsets_b52.glb")
	if err != nil {
		t.Fatal(err)
	}
	gotDoc, _ := loadGLBParts(t, glb)
	wantDoc, _ := loadGLBParts(t, wantData)
	// The index of each mesh's render UV map among its maps, as the fixture sets it.
	render := map[string]int{"grid": 0, "render_second": 1, "single": 0}
	wantSets := map[string]int{"grid": 3, "render_second": 2, "single": 1}
	for name, ri := range render {
		g, w := uvVertices(t, gotDoc, name, -1), uvVertices(t, wantDoc, name, ri)
		t.Logf("%s: %d vertices, Blender's %d", name, len(g), len(w))
		if len(w) == 0 || strings.Count(w[0], "|") != wantSets[name] {
			t.Fatalf("%s: Blender's vertices %v, want %d UV sets", name, w, wantSets[name])
		}
		if !slices.Equal(g, w) {
			t.Errorf("%s: vertices\n%v\nBlender's\n%v", name, g, w)
		}
	}
}

// uvVertices returns the vertices of the node's primitive, each its position and its UV sets, sorted. With render at 0 or more, the set of that index is put first, as kiln orders them.
func uvVertices(t *testing.T, doc *gltf.Document, name string, render int) []string {
	t.Helper()
	for _, n := range doc.Nodes {
		if n.Name != name || n.Mesh < 0 {
			continue
		}
		prims := doc.Meshes[n.Mesh].Primitives
		if len(prims) != 1 {
			t.Fatalf("%s: %d primitives", name, len(prims))
		}
		p := prims[0]
		sets := slices.Clone(p.TexCoords)
		if render > 0 {
			r := sets[render]
			sets = append([][]math3d.Vec2{r}, slices.Delete(sets, render, render+1)...)
		}
		r := func(v float32) string { return fmt.Sprintf("%.4f", math.Round(float64(v)*1e4)/1e4+0) }
		var out []string
		for i, v := range p.Positions {
			var b strings.Builder
			b.WriteString(r(v.X) + "," + r(v.Y) + "," + r(v.Z))
			for _, s := range sets {
				b.WriteString("|" + r(s[i].X) + "," + r(s[i].Y))
			}
			out = append(out, b.String())
		}
		slices.Sort(out)
		return out
	}
	t.Fatalf("no mesh node %s", name)
	return nil
}
