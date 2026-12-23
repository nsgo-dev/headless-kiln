package sceneimport

import (
	"os"
	"strings"
	"testing"
)

// TestBlendNodeWarnings holds that what a Geometry Nodes modifier reports on the scene while it is evaluated reaches the report: of the String to Curves texts in text_b52.blend, only the one without a font says that Go Regular replaces Blender's built-in font.
func TestBlendNodeWarnings(t *testing.T) {
	const dir = "../../formats/blendgeo/testdata/curve"
	data, err := os.ReadFile(dir + "/text_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	// The texts are curves, which the GLB leaves out, so the conversion fails for want of triangles after the modifiers have run.
	_, rep, _ := ConvertBlend(data, os.DirFS(dir), ".", BlendOptions{})
	var got []string
	for _, d := range rep.Dropped {
		if strings.Contains(d.Detail, "built-in font is replaced by Go Regular") {
			got = append(got, d.Target)
		}
	}
	if len(got) != 1 || got[0] != "no_font" {
		t.Errorf("Go Regular reported for %v, want only no_font", got)
	}
}
