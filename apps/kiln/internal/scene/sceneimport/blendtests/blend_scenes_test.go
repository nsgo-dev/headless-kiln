package blendtests

import (
	"encoding/binary"
	"encoding/json"
	"maps"
	"math"
	"os"
	"slices"
	"strconv"
	"strings"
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

// TestConvertBlendLinkedScenes converts a scene and its linked copy, which hold the same lamp, cube and point cloud (testdata/gen/make_scenelinks_fixtures.py), with BlendOptions.Extras. Each glTF scene holds nodes of its own for the objects, and each scene's light and material clips and points land on its own nodes: the lamp's power clip animates the light of its scene's lamp node, the material clip the material its cube draws with, which the two cubes share with their mesh, and its cloud's node draws the points. The scenes, the lamp nodes, their lights, the material and the clips carry their custom properties.
func TestConvertBlendLinkedScenes(t *testing.T) {
	data, err := os.ReadFile("../testdata/scenelinks_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	glb, rep, err := sceneimport.ConvertBlend(data, fstest.MapFS{}, ".", sceneimport.BlendOptions{Extras: true})
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range rep.Dropped {
		t.Errorf("dropped %+v", d)
	}
	var js struct {
		Scene  int
		Scenes []struct {
			Name   string
			Nodes  []int
			Extras map[string]any
		}
		Nodes []struct {
			Name       string
			Mesh       *int
			Extras     map[string]any
			Extensions struct {
				Lights *struct{ Light int } `json:"KHR_lights_punctual"`
			}
		}
		Meshes []struct {
			Primitives []struct {
				Mode     *int
				Material *int
			}
		}
		Materials  []struct{ Extras map[string]any }
		Extensions struct {
			Lights *struct {
				Lights []struct{ Extras map[string]any }
			} `json:"KHR_lights_punctual"`
		}
		Animations []struct {
			Name   string
			Extras map[string]any
		}
	}
	n := binary.LittleEndian.Uint32(glb[12:16])
	if err := json.Unmarshal(glb[20:20+n], &js); err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(glb, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(js.Scenes) != 2 || js.Scenes[js.Scene].Name != "Main" {
		t.Fatalf("scenes %+v, default %d", js.Scenes, js.Scene)
	}
	byScene := map[string]map[string]int{}
	var boxMeshes []int
	for _, s := range js.Scenes {
		if g := s.Extras["tag"]; g != strings.ToLower(s.Name) {
			t.Errorf("scene %s extras %v", s.Name, s.Extras)
		}
		nodes := map[string]int{}
		for _, r := range s.Nodes {
			nodes[js.Nodes[r].Name] = r
		}
		byScene[s.Name] = nodes
		for _, name := range []string{"Lamp", "Box", "Cloud"} {
			if _, ok := nodes[name]; !ok {
				t.Fatalf("scene %s has no node %s: %v", s.Name, name, nodes)
			}
		}
		lamp := js.Nodes[nodes["Lamp"]]
		if lamp.Extras["role"] != "key" || lamp.Extensions.Lights == nil {
			t.Fatalf("scene %s: lamp node %+v", s.Name, lamp)
		}
		if ex := js.Extensions.Lights.Lights[lamp.Extensions.Lights.Light].Extras; ex["watts"] != 100.0 {
			t.Errorf("scene %s: lamp light extras %v", s.Name, ex)
		}
		cloud := js.Nodes[nodes["Cloud"]]
		if cloud.Mesh == nil || len(js.Meshes[*cloud.Mesh].Primitives) != 1 || js.Meshes[*cloud.Mesh].Primitives[0].Mode == nil || *js.Meshes[*cloud.Mesh].Primitives[0].Mode != 0 {
			t.Errorf("scene %s: the cloud node draws no points: %+v", s.Name, cloud)
		}
		box := js.Nodes[nodes["Box"]]
		if box.Mesh == nil {
			t.Fatalf("scene %s: the box draws no mesh", s.Name)
		}
		boxMeshes = append(boxMeshes, *box.Mesh)
	}
	if boxMeshes[0] != boxMeshes[1] || byScene["Main"]["Box"] == byScene["Copy"]["Box"] {
		t.Errorf("the boxes' nodes %d and %d draw meshes %v, want two nodes drawing one mesh", byScene["Main"]["Box"], byScene["Copy"]["Box"], boxMeshes)
	}
	mat := *js.Meshes[boxMeshes[0]].Primitives[0].Material
	if js.Materials[mat].Extras["finish"] != "matte" {
		t.Errorf("material extras %v", js.Materials[mat].Extras)
	}
	// Each clip of the fixture is written once for each scene, animating what that scene draws: the lamp clips the two lamp nodes' lights, the material clips the one material.
	want := map[string][]string{"BoxMatAction": {}, "LampAction": {}}
	for _, s := range js.Scenes {
		light := js.Nodes[byScene[s.Name]["Lamp"]].Extensions.Lights.Light
		want["LampAction"] = append(want["LampAction"], "/extensions/KHR_lights_punctual/lights/"+strconv.Itoa(light)+"/intensity")
		want["BoxMatAction"] = append(want["BoxMatAction"], "/materials/"+strconv.Itoa(mat)+"/pbrMetallicRoughness/baseColorFactor")
	}
	got := map[string][]string{}
	values := map[string][]float32{}
	for ai, a := range doc.Animations {
		if a.Name == "LampAction" && js.Animations[ai].Extras["take"] != 3.0 {
			t.Errorf("clip %d %s extras %v", ai, a.Name, js.Animations[ai].Extras)
		}
		if len(a.Pointers) != 1 {
			t.Errorf("clip %d %s has %d pointer channels", ai, a.Name, len(a.Pointers))
			continue
		}
		p := a.Pointers[0]
		got[a.Name] = append(got[a.Name], p.Pointer)
		if v, ok := values[a.Name]; ok && !slices.Equal(v, p.Values) {
			t.Errorf("the two %s clips key %v and %v", a.Name, v, p.Values)
		}
		values[a.Name] = p.Values
	}
	for name, w := range want {
		g := got[name]
		slices.Sort(g)
		slices.Sort(w)
		if !slices.Equal(g, w) {
			t.Errorf("clips %s animate %v, want %v", name, g, w)
		}
	}
	if len(got) != len(want) {
		t.Errorf("clips %v, want %v", slices.Sorted(maps.Keys(got)), slices.Sorted(maps.Keys(want)))
	}
}
