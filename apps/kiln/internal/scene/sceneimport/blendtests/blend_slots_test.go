package blendtests

import (
	"os"
	"testing"
	"testing/fstest"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneimport"
)

// TestConvertBlendActionSlotsMatchBlender converts the slots fixture (testdata/gen/make_slots_fixtures.py), whose actions animate through several slots, and holds kiln's clips to Blender's glTF export (matchBlenderChannels): the first slot each ID plays an action through is the action's clip, Moves, Bob, Faces and Shared, Shared keying both objects that play it, and each further slot a clip named after the action and the slot, Moves-Alt for the armature's second bone slot, Bob-Other for the second NLA track's and Faces-Alt for the shape keys', the shape key clips sampled with the shape keys' NLA track playing under them; nothing is reported.
func TestConvertBlendActionSlotsMatchBlender(t *testing.T) {
	matchBlenderChannels(t, "deform/actions/slots_b52", 18)
	data, err := os.ReadFile(blendTestdata + "deform/actions/slots_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	_, rep, err := sceneimport.ConvertBlend(data, fstest.MapFS{}, ".", sceneimport.BlendOptions{})
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range rep.Dropped {
		t.Errorf("dropped %+v", d)
	}
}

// TestConvertBlendSharedMaterials converts twenty linked duplicates of a crate and twelve pieces of one trim sheet, whose materials have a normal map (testdata/gen/make_sharedmat_fixtures.py), and holds each material and the images it uses to Blender's glTF export: one material for all its objects, with its images once. A material that reads the mesh, its colour the object-space height, is one for the linked duplicates it comes out the same for and another for a cube of another height.
func TestConvertBlendSharedMaterials(t *testing.T) {
	data, err := os.ReadFile("../testdata/sharedmat_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	glb, rep, err := sceneimport.ConvertBlend(data, fstest.MapFS{}, ".", sceneimport.BlendOptions{})
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range rep.Dropped {
		t.Errorf("dropped %+v", d)
	}
	want, err := os.ReadFile("../testdata/sharedmat_b52.glb")
	if err != nil {
		t.Fatal(err)
	}
	got, blender := materialUse(t, glb), materialUse(t, want)
	for name, w := range blender {
		if name != "grime" && got[name] != w {
			t.Errorf("%s: %+v, Blender's %+v", name, got[name], w)
		}
	}
	if g, h := got["grime"], got["grime (grime.half)"]; g.objects != 2 || h.objects != 1 || g.images != 1 || h.images != 1 {
		t.Errorf("grime: %+v on the linked duplicates and %+v on the cube of another height", g, h)
	}
	if len(got) != len(blender)+1 {
		t.Errorf("materials %v, Blender's %v and one more for the other height", got, blender)
	}
}

// matUse is how many objects draw with a material and how many images it uses.
type matUse struct{ objects, images int }

// materialUse returns the materials of a GLB by name.
func materialUse(t *testing.T, glb []byte) map[string]matUse {
	t.Helper()
	doc, err := gltf.Load(glb, nil)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]matUse{}
	for i, m := range doc.Materials {
		if _, ok := out[m.Name]; ok {
			t.Errorf("two materials are named %s", m.Name)
		}
		images := map[int]bool{}
		for _, tex := range []*gltf.TextureRef{m.BaseColorTexture, m.MetallicRoughnessTexture, m.NormalTexture, m.OcclusionTexture, m.EmissiveTexture} {
			if tex != nil {
				images[doc.Textures[tex.TextureIndex].Source] = true
			}
		}
		u := matUse{images: len(images)}
		for _, n := range doc.Nodes {
			if n.Mesh < 0 {
				continue
			}
			for _, p := range doc.Meshes[n.Mesh].Primitives {
				if p.Material == i {
					u.objects++
				}
			}
		}
		out[m.Name] = u
	}
	return out
}
