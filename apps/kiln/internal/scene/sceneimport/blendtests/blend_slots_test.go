package blendtests

import (
	"os"
	"testing"
	"testing/fstest"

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
