package blendtests

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"testing"
	"testing/fstest"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneimport"
)

// glbExtras returns the extras a GLB holds, keyed by where they are: "node <name>", "mesh of <node>", "camera of <node>", "light of <node>", "material <name>", "animation <name>" and "scene <name>".
func glbExtras(t *testing.T, glb []byte) map[string]any {
	t.Helper()
	n := int(binary.LittleEndian.Uint32(glb[12:]))
	type named struct {
		Name   string
		Extras any
	}
	var doc struct {
		Nodes []struct {
			Name       string
			Extras     any
			Mesh       *int
			Camera     *int
			Extensions struct {
				Light *struct{ Light int } `json:"KHR_lights_punctual"`
			}
		}
		Meshes, Cameras, Materials, Animations, Scenes []named
		Extensions                                     struct {
			Lights *struct{ Lights []named } `json:"KHR_lights_punctual"`
		}
	}
	if err := json.Unmarshal(glb[20:20+n], &doc); err != nil {
		t.Fatal(err)
	}
	out := map[string]any{}
	put := func(key string, v any) {
		if v != nil {
			out[key] = v
		}
	}
	for _, nd := range doc.Nodes {
		put("node "+nd.Name, nd.Extras)
		if nd.Mesh != nil {
			put("mesh of "+nd.Name, doc.Meshes[*nd.Mesh].Extras)
		}
		if nd.Camera != nil {
			put("camera of "+nd.Name, doc.Cameras[*nd.Camera].Extras)
		}
		if l := nd.Extensions.Light; l != nil && doc.Extensions.Lights != nil {
			put("light of "+nd.Name, doc.Extensions.Lights.Lights[l.Light].Extras)
		}
	}
	for kind, l := range map[string][]named{"material": doc.Materials, "animation": doc.Animations, "scene": doc.Scenes} {
		for _, x := range l {
			put(kind+" "+x.Name, x.Extras)
		}
	}
	return out
}

// TestConvertBlendExtrasMatchBlender converts the extras fixture (testdata/gen/make_extras_fixtures.py) with BlendOptions.Extras and holds the extras of kiln's GLB to those of Blender's glTF export of it with Custom Properties on: every property kind on objects, the copy a collection instances, mesh data beside its morph targets' names, a material, camera and light data, a bone, an action and the scene, an add-on's property among the system properties, and none of the bytes, the cycles group, a pose bone's property or a curve's data's. Without the option the GLB has no extras but the morph targets' names.
func TestConvertBlendExtrasMatchBlender(t *testing.T) {
	data, err := os.ReadFile(blendTestdata + "inst/extras_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	ref, err := os.ReadFile(blendTestdata + "inst/extras_b52.glb")
	if err != nil {
		t.Fatal(err)
	}
	glb, _, err := sceneimport.ConvertBlend(data, fstest.MapFS{}, ".", sceneimport.BlendOptions{Extras: true})
	if err != nil {
		t.Fatal(err)
	}
	got, want := glbExtras(t, glb), glbExtras(t, ref)
	if len(want) < 10 {
		t.Fatalf("Blender's export holds only %v", want)
	}
	for key, w := range want {
		if g, ok := got[key]; !ok || !reflect.DeepEqual(g, w) {
			t.Errorf("%s: extras %s, Blender's %s", key, jsonText(g), jsonText(w))
		}
	}
	for key, g := range got {
		if _, ok := want[key]; !ok {
			t.Errorf("%s: extras %s, which Blender does not write", key, jsonText(g))
		}
	}
	plain, _, err := sceneimport.ConvertBlend(data, fstest.MapFS{}, ".", sceneimport.BlendOptions{})
	if err != nil {
		t.Fatal(err)
	}
	// The morph targets' names are written without it, as Blender's exporter writes them.
	if ex := glbExtras(t, plain); len(ex) != 1 || !reflect.DeepEqual(ex["mesh of Props"], map[string]any{"targetNames": []any{"Grow"}}) {
		t.Errorf("without Extras the GLB holds %v", ex)
	}
}

func jsonText(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return fmt.Sprint(v)
	}
	return string(b)
}
