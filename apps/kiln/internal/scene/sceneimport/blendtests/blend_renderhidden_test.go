package blendtests

import (
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneimport"
)

// TestConvertBlendRenderHiddenMatchBlender converts the render-hidden fixture (testdata/gen/make_renderhidden_fixtures.py) and holds kiln to Blender's glTF exporter with its default settings: every node it writes, the objects and collections hidden in renders among them, and a report naming exactly the objects its Renderable Objects option would leave out, Cutter and RParent each for itself and the rest under the collection WGTS that hides them.
func TestConvertBlendRenderHiddenMatchBlender(t *testing.T) {
	data, err := os.ReadFile(blendTestdata + "inst/renderhidden_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	ref, err := os.ReadFile(blendTestdata + "inst/renderhidden_b52.glb")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(blendTestdata + "inst/renderhidden_b52.json")
	if err != nil {
		t.Fatal(err)
	}
	var truth struct {
		Unrenderable []string `json:"unrenderable"`
	}
	if err := json.Unmarshal(raw, &truth); err != nil {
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
		for _, n := range doc.Nodes {
			out = append(out, n.Name)
		}
		slices.Sort(out)
		return out
	}
	if g, w := names(got), names(want); !slices.Equal(g, w) {
		t.Errorf("kiln writes nodes %q, Blender %q", g, w)
	}
	reported := map[string]string{}
	for _, d := range rep.Dropped {
		if d.Kind == "render_hidden" {
			reported[d.Target] = d.Detail
		}
	}
	// Lone, which both WGTS and Hidden2 hold, is listed under the first of them in the file, Hidden2.
	if len(reported) != 4 {
		t.Errorf("render_hidden reports %v, want Cutter, RParent, WGTS and Hidden2", reported)
	}
	listed := func(name string) bool {
		if _, ok := reported[name]; ok {
			return true
		}
		return strings.Contains(reported["WGTS"], name) || strings.Contains(reported["Hidden2"], name)
	}
	for _, name := range truth.Unrenderable {
		if !listed(name) {
			t.Errorf("%s, which Renderable Objects leaves out, is not reported", name)
		}
	}
	for _, name := range []string{"RChild", "ViewportOff", "Dual", "WGT-c", "EX1", "Plain"} {
		if listed(name) {
			t.Errorf("%s, which Renderable Objects keeps, is reported", name)
		}
	}
}
