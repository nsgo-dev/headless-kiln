package blendtests

import (
	"encoding/json"
	"math"
	"os"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneimport"
)

// TestConvertBlendHideRenderScalesToZero converts the visibility fixture (testdata/gen/make_visibility_fixtures.py) and checks each object's clip scales it to zero at the frames Blender hides it from renders and keeps it whole at the others, its keyed location as Blender evaluates it, and that the keyed render visibility, the child shrinking with its parent and the keyed viewport visibility are reported.
func TestConvertBlendHideRenderScalesToZero(t *testing.T) {
	data, err := os.ReadFile(blendTestdata + "deform/visibility_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(blendTestdata + "deform/visibility_b52.json")
	if err != nil {
		t.Fatal(err)
	}
	var truth struct {
		Frames map[string]map[string]struct {
			Hidden   bool
			Location [3]float64
		}
	}
	if err := json.Unmarshal(raw, &truth); err != nil {
		t.Fatal(err)
	}
	glb, rep, err := sceneimport.ConvertBlend(data, fstest.MapFS{}, ".", sceneimport.BlendOptions{})
	if err != nil {
		t.Fatal(err)
	}
	reported := func(target string, parts ...string) bool {
		for _, d := range rep.Dropped {
			if d.Target == target && strings.Contains(d.Detail, parts[0]) && (len(parts) < 2 || strings.Contains(d.Detail, parts[1])) {
				return true
			}
		}
		return false
	}
	if !reported("Blink", "hide_render", "children") {
		t.Errorf("Blink's hide_render and its child are not reported: %+v", rep.Dropped)
	}
	if !reported("Ghost", "hide_render") || reported("Ghost", "children") {
		t.Errorf("Ghost's hide_render is not reported as one without children: %+v", rep.Dropped)
	}
	if !reported("Ghost", "hide_viewport") {
		t.Errorf("Ghost's hide_viewport is not reported: %+v", rep.Dropped)
	}
	doc, err := gltf.Load(glb, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"Blink", "Ghost"} {
		var clip *gltf.Animation
		for i := range doc.Animations {
			if doc.Animations[i].Name == name+"Action" {
				clip = &doc.Animations[i]
			}
		}
		if clip == nil {
			t.Fatalf("no clip %sAction", name)
		}
		for f := 1; f <= 12; f++ {
			want := truth.Frames[strconv.Itoa(f)][name]
			var found bool
			for _, s := range clip.Sample(float32(f) / 24) {
				if doc.Nodes[s.Node].Name != name {
					continue
				}
				switch s.Path {
				case gltf.PathScale:
					found = true
					if hidden := s.Scale.Len() < 1e-6; hidden != want.Hidden || (!hidden && math.Abs(float64(s.Scale.Len())-math.Sqrt(3)) > 1e-4) {
						t.Errorf("%s at frame %d: scale %v, want hidden %v", name, f, s.Scale, want.Hidden)
					}
				case gltf.PathTranslation:
					// Blender's Z up is glTF's Y up: Blender's X stays X.
					if math.Abs(float64(s.Translation.X)-want.Location[0]) > 1e-4 {
						t.Errorf("%s at frame %d: x %g, want %g", name, f, s.Translation.X, want.Location[0])
					}
				}
			}
			if !found {
				t.Errorf("%s at frame %d: no scale channel", name, f)
			}
		}
	}
}
