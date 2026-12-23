package blendtests

import (
	"encoding/json"
	"os"
	"testing"
	"testing/fstest"

	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/gobolditalic"
	"golang.org/x/image/font/gofont/goitalic"
	"golang.org/x/image/font/gofont/goregular"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneimport"
)

// TestConvertBlendText converts the text fixture with the Go fonts it names beside it: every text object becomes a mesh node with as many triangles as Blender's mesh, and only the truncated text box and the built-in font are reported. A font missing from the directory leaves its text out, reported.
func TestConvertBlendText(t *testing.T) {
	data, err := os.ReadFile(blendTestdata + "text_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	fsys := fstest.MapFS{
		"fixtures/Go-Regular.ttf":     {Data: goregular.TTF},
		"fixtures/Go-Bold.ttf":        {Data: gobold.TTF},
		"fixtures/Go-Italic.ttf":      {Data: goitalic.TTF},
		"fixtures/Go-Bold-Italic.ttf": {Data: gobolditalic.TTF},
	}
	glb, rep, err := sceneimport.ConvertBlend(data, fsys, "fixtures", sceneimport.BlendOptions{})
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range rep.Dropped {
		if d.Target != "box_truncate" && d.Target != "builtin" {
			t.Errorf("dropped %+v", d)
		}
	}
	golden, err := os.ReadFile(blendTestdata + "text_b52.json")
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

	_, rep, err = sceneimport.ConvertBlend(data, fstest.MapFS{}, ".", sceneimport.BlendOptions{})
	if err != nil {
		t.Fatal(err)
	}
	missing := 0
	for _, d := range rep.Dropped {
		if d.Kind == "text" && d.Target == "text_plain" {
			missing++
		}
	}
	if missing == 0 {
		t.Errorf("a missing font is not reported: %+v", rep.Dropped)
	}
}
