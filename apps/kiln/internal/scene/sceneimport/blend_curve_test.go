package sceneimport

import (
	"encoding/json"
	"os"
	"testing"
)

// TestConvertBlendCurves converts the curve and surface fixture: every object Blender evaluates to faces becomes a mesh node with as many triangles as Blender's mesh, a wire-only curve none, as Blender's glTF exporter leaves loose edges out, and nothing is reported left out.
func TestConvertBlendCurves(t *testing.T) {
	glb, rep := convertFixture(t, "curves_b52")
	if len(rep.Dropped) != 0 {
		t.Errorf("dropped %+v", rep.Dropped)
	}
	data, err := os.ReadFile(blendTestdata + "curves_b52.json")
	if err != nil {
		t.Fatal(err)
	}
	var g struct {
		Objects map[string]struct {
			Faces [][]int32 `json:"faces"`
		} `json:"objects"`
	}
	if err := json.Unmarshal(data, &g); err != nil {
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
}
