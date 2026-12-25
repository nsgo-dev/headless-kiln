package blendtests

import (
	"os"
	"testing"
	"testing/fstest"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneimport"
)

// TestConvertBlendMeshNamesMatchBlender converts the fixture of objects whose data has another name (testdata/gen/make_meshnames_fixtures.py) and holds the names to Blender's glTF export of it: each node named after its object and its mesh after the object's data, with modifiers, shape keys, a skin, text and a curve too.
func TestConvertBlendMeshNamesMatchBlender(t *testing.T) {
	data, err := os.ReadFile("../testdata/meshnames_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	ref, err := os.ReadFile("../testdata/meshnames_b52.glb")
	if err != nil {
		t.Fatal(err)
	}
	glb, _, err := sceneimport.ConvertBlend(data, fstest.MapFS{}, ".", sceneimport.BlendOptions{})
	if err != nil {
		t.Fatal(err)
	}
	// read returns the name of each mesh node's mesh by node name.
	read := func(b []byte) map[string]string {
		doc, err := gltf.Load(b, nil)
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]string{}
		for _, n := range doc.Nodes {
			if n.Mesh >= 0 {
				out[n.Name] = doc.Meshes[n.Mesh].Name
			}
		}
		return out
	}
	got, want := read(glb), read(ref)
	if len(want) != 10 || len(got) != len(want) {
		t.Errorf("%d mesh nodes, Blender writes %d, want 10", len(got), len(want))
	}
	for node, w := range want {
		if g, ok := got[node]; !ok || g != w {
			t.Errorf("node %s draws mesh %q, Blender's %q", node, g, w)
		}
	}
}
