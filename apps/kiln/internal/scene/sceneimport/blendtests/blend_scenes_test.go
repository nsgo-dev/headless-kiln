package blendtests

import (
	"math"
	"os"
	"slices"
	"testing"
	"testing/fstest"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneimport"
)

// TestConvertBlendScenesMatchBlender converts the scenes fixture (testdata/gen/make_scenes_fixtures.py), four scenes saved showing Main with Backdrop as its background set, and holds kiln's GLB to Blender's glTF export of it: the same glTF scenes in the same order, Main the default, each with the nodes of the same names, kinds and world transforms, the object two scenes share drawing one mesh, and the location channel of Alpha's Mover, keyed at Alpha's 30 frames per second, at every frame.
func TestConvertBlendScenesMatchBlender(t *testing.T) {
	data, err := os.ReadFile(blendTestdata + "inst/scenes_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	ref, err := os.ReadFile(blendTestdata + "inst/scenes_b52.glb")
	if err != nil {
		t.Fatal(err)
	}
	glb, rep, err := sceneimport.ConvertBlend(data, fstest.MapFS{}, ".", sceneimport.BlendOptions{})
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
	names := func(doc *gltf.Document) []string {
		var out []string
		for _, s := range doc.Scenes {
			out = append(out, s.Name)
		}
		return out
	}
	if g, w := names(got), names(want); !slices.Equal(g, w) || len(w) != 4 {
		t.Fatalf("scenes %q, Blender %q", g, w)
	}
	if !slices.Equal(rep.Scenes, names(want)) {
		t.Errorf("report names scenes %q, Blender writes %q", rep.Scenes, names(want))
	}
	if got.Scene != want.Scene || want.Scene != 3 {
		t.Errorf("default scene %d, Blender %d", got.Scene, want.Scene)
	}
	// nodes lists the nodes under a scene's roots by name.
	nodes := func(doc *gltf.Document, s int) map[string]int {
		out := map[string]int{}
		var walk func(i int)
		walk = func(i int) {
			out[doc.Nodes[i].Name] = i
			for _, c := range doc.Nodes[i].Children {
				walk(c)
			}
		}
		for _, r := range doc.Scenes[s].Roots {
			walk(r)
		}
		return out
	}
	for s := range want.Scenes {
		gn, wn := nodes(got, s), nodes(want, s)
		if len(gn) != len(wn) {
			t.Errorf("scene %s: kiln writes %d nodes, Blender %d", want.Scenes[s].Name, len(gn), len(wn))
		}
		for name, wi := range wn {
			gi, ok := gn[name]
			if !ok {
				t.Errorf("scene %s: kiln writes no node %s", want.Scenes[s].Name, name)
				continue
			}
			g, w := got.Nodes[gi], want.Nodes[wi]
			if (g.Mesh >= 0) != (w.Mesh >= 0) || (g.Camera >= 0) != (w.Camera >= 0) {
				t.Errorf("scene %s: %s draws mesh %d and camera %d, Blender %d and %d", want.Scenes[s].Name, name, g.Mesh, g.Camera, w.Mesh, w.Camera)
			}
			for k := range 16 {
				if d := math.Abs(float64(g.WorldMatrix[k] - w.WorldMatrix[k])); d > 1e-4 {
					t.Errorf("scene %s: %s world matrix %v, Blender %v", want.Scenes[s].Name, name, g.WorldMatrix, w.WorldMatrix)
					break
				}
			}
		}
	}
	shared := func(doc *gltf.Document) []int {
		var out []int
		for s := range doc.Scenes {
			if i, ok := nodes(doc, s)["Shared"]; ok {
				out = append(out, doc.Nodes[i].Mesh)
			}
		}
		return out
	}
	if g := shared(got); len(g) != 2 || g[0] != g[1] {
		t.Errorf("the two Shared nodes draw meshes %v, Blender's one mesh", g)
	}
	if len(got.Meshes) != len(want.Meshes) {
		t.Errorf("kiln writes %d meshes, Blender %d", len(got.Meshes), len(want.Meshes))
	}
	channel := func(doc *gltf.Document) *gltf.AnimationChannel {
		for ai := range doc.Animations {
			for ci := range doc.Animations[ai].Channels {
				c := &doc.Animations[ai].Channels[ci]
				if c.TargetNode >= 0 && doc.Nodes[c.TargetNode].Name == "Mover" && c.Path == gltf.PathTranslation {
					return c
				}
			}
		}
		return nil
	}
	gc, wc := channel(got), channel(want)
	if gc == nil || wc == nil {
		t.Fatalf("Mover's location channel: kiln %v, Blender %v", gc != nil, wc != nil)
	}
	for f := 1.0; f <= 6; f += 0.5 {
		at := float32(f / 30)
		if d := vecDiff(gc.Sample(at).Translation, wc.Sample(at).Translation); d > 1e-4 {
			t.Errorf("Mover at frame %g differs from Blender's by %g", f, d)
		}
	}
}
