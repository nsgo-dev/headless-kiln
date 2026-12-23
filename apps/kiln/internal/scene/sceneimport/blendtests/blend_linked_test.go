package blendtests

import (
	"os"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneimport"
)

// TestConvertBlendLinkedLibrariesMatchBlenderGLTF converts a scene made of data linked from two other .blend files, read beside it, and compares it with Blender's glTF export of the scene: every mesh node, the copies of the linked collection and of the collection its library links in turn, the object linked directly and the overridden one, by triangles, world bounds and vertices, and the materials the libraries hold. The object whose library is missing is reported and left out.
func TestConvertBlendLinkedLibrariesMatchBlenderGLTF(t *testing.T) {
	dir := blendTestdata + "linked"
	data, err := os.ReadFile(dir + "/scene_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	glb, rep, err := sceneimport.ConvertBlend(data, os.DirFS(dir), ".", sceneimport.BlendOptions{})
	if err != nil {
		t.Fatal(err)
	}
	dropped := map[string]bool{}
	for _, d := range rep.Dropped {
		if d.Kind != "linked_library" {
			t.Errorf("dropped %+v", d)
		}
		dropped[d.Target] = true
	}
	if !dropped["Ghost"] || !dropped["gone_b52.blend"] || len(dropped) != 2 {
		t.Errorf("dropped %v, want Ghost and its library gone_b52.blend", dropped)
	}
	gotDoc, got := loadGLBParts(t, glb)
	wantData, err := os.ReadFile(dir + "/scene_b52.glb")
	if err != nil {
		t.Fatal(err)
	}
	wantDoc, want := loadGLBParts(t, wantData)
	// Blender exported the scene while the missing library was still there.
	delete(want, "Ghost")
	compareGLBParts(t, got, want)
	checkBlendMaterials(t, gotDoc, wantDoc)
}
