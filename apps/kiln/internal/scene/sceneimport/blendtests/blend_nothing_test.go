package blendtests

import (
	"math"
	"os"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneimport"
)

// TestConvertBlendDrawingNothingMatchesBlender converts the fixture that draws nothing (testdata/gen/make_nothing_fixtures.py), a camera, a light, an empty and a Grease Pencil object with no strokes, and holds its nodes to Blender's glTF export of it: the same names, parents and world transforms, the camera and the light on theirs, and Report.Draws false.
func TestConvertBlendDrawingNothingMatchesBlender(t *testing.T) {
	const dir = "../testdata/"
	data, err := os.ReadFile(dir + "nothing_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	glb, rep, err := sceneimport.ConvertBlend(data, os.DirFS(dir), ".", sceneimport.BlendOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Draws() {
		t.Errorf("the report draws %d triangles, %d points and %d curves, want none", rep.Triangles, rep.Points, rep.Curves)
	}
	ref, err := os.ReadFile(dir + "nothing_b52.glb")
	if err != nil {
		t.Fatal(err)
	}
	got, err := gltf.Load(glb, nil)
	if err != nil {
		t.Fatal(err)
	}
	want, err := gltf.Load(ref, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(want.Nodes) != 4 {
		t.Fatalf("Blender writes %d nodes, want 4", len(want.Nodes))
	}
	if len(got.Nodes) != len(want.Nodes) || len(got.Meshes) != 0 {
		t.Errorf("kiln writes %d nodes and %d meshes, Blender %d and none", len(got.Nodes), len(got.Meshes), len(want.Nodes))
	}
	parentName := func(doc *gltf.Document, i int) string {
		if p := doc.Nodes[i].Parent; p >= 0 {
			return doc.Nodes[p].Name
		}
		return ""
	}
	byName := map[string]int{}
	for i, n := range got.Nodes {
		byName[n.Name] = i
	}
	for i, w := range want.Nodes {
		gi, ok := byName[w.Name]
		if !ok {
			t.Errorf("no node %s", w.Name)
			continue
		}
		g := got.Nodes[gi]
		if gp, wp := parentName(got, gi), parentName(want, i); gp != wp {
			t.Errorf("%s: parent %q, Blender %q", w.Name, gp, wp)
		}
		if (g.Camera >= 0) != (w.Camera >= 0) || (g.Light >= 0) != (w.Light >= 0) {
			t.Errorf("%s: camera %d and light %d, Blender %d and %d", w.Name, g.Camera, g.Light, w.Camera, w.Light)
		}
		for k := range 16 {
			if d := math.Abs(float64(g.WorldMatrix[k] - w.WorldMatrix[k])); d > 1e-4 {
				t.Errorf("%s: world matrix %v, Blender %v", w.Name, g.WorldMatrix, w.WorldMatrix)
				break
			}
		}
	}
}
