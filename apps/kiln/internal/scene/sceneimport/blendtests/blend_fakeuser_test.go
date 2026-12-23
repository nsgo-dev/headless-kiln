package blendtests

import (
	"os"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneimport"
)

// TestConvertBlendFakeUserActionsMatchBlender converts the fake-user fixture (testdata/gen/make_fakeuser_fixtures.py), whose actions no object plays, and holds kiln's clips to Blender's glTF export (matchBlenderChannels): Walk, Wave and Jump, which key the file's one armature's bones, Jump its location too, are clips of the armature, and Spin, which keys only an object, and Smile, which keys shape keys, are reported and left out, as the exporter leaves them out.
func TestConvertBlendFakeUserActionsMatchBlender(t *testing.T) {
	matchBlenderChannels(t, "deform/actions/fakeuser_b52", 28)
	data, err := os.ReadFile(blendTestdata + "deform/actions/fakeuser_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	_, rep, err := sceneimport.ConvertBlend(data, fstest.MapFS{}, ".", sceneimport.BlendOptions{})
	if err != nil {
		t.Fatal(err)
	}
	var left []string
	for _, d := range rep.Dropped {
		if d.Kind == "animation" && strings.HasPrefix(d.Detail, "no object plays the action") {
			left = append(left, d.Target)
			continue
		}
		t.Errorf("dropped %+v", d)
	}
	if !slices.Equal(left, []string{"Smile", "Spin"}) {
		t.Errorf("actions reported left out %v, want Smile and Spin", left)
	}
}
