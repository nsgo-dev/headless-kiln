package blendtests

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneimport"
)

// TestConvertBlendMetaballs converts the metaball fixture: each family's base object becomes a mesh node with as many triangles as Blender's mesh, its members carry no mesh, and nothing is reported.
func TestConvertBlendMetaballs(t *testing.T) {
	data, err := os.ReadFile(blendTestdata + "meta_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	glb, rep, err := sceneimport.ConvertBlend(data, nil, ".", sceneimport.BlendOptions{})
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range rep.Dropped {
		t.Errorf("dropped %+v", d)
	}
	golden, err := os.ReadFile(blendTestdata + "meta_b52.json")
	if err != nil {
		t.Fatal(err)
	}
	var g struct {
		Objects map[string]struct {
			Faces [][]int32 `json:"faces"`
		} `json:"objects"`
	}
	if err := json.Unmarshal(golden, &g); err != nil {
		t.Fatal(err)
	}
	_, got := loadGLBParts(t, glb)
	for name, o := range g.Objects {
		want := 0
		for _, f := range o.Faces {
			want += len(f) - 2
		}
		tris := 0
		for _, p := range got[name] {
			tris += p.triangles
		}
		if tris != want {
			t.Errorf("%s: %d triangles, Blender's mesh has %d", name, tris, want)
		}
	}
	for _, name := range []string{"Fam.001", "Fam.002"} {
		if len(got[name]) != 0 {
			t.Errorf("%s: a family member has a mesh", name)
		}
	}
	if rep.Meshes != len(g.Objects) {
		t.Errorf("%d meshes, want %d", rep.Meshes, len(g.Objects))
	}
}
