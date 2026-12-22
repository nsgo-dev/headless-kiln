package blend

import (
	"os"
	"slices"
	"testing"
)

// TestUnimportedAnimationIsReported reads the animation report fixture (testdata/gen/make_animreport_fixtures.py) and checks the reader names each piece of animation it leaves out: keyed camera, light and material node data, a driven world, NLA strips that blend in and out or animate their influence, and an active action that extrapolates by Nothing.
func TestUnimportedAnimationIsReported(t *testing.T) {
	data, err := os.ReadFile("testdata/deform/animreport_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	sc, err := Read(data)
	if err != nil {
		t.Fatal(err)
	}
	want := []Warning{
		{"animation", "Mover", `the active action "Spin" extrapolates by Nothing, which is left out; it holds its ends`},
		{"animation", "NlaTrack", `the NLA strip "Slide" blends in or out, which is left out; it plays at its full influence throughout`},
		{"animation", "NlaTrack.001", `the NLA strip "Lift" animates its influence or time, which is left out`},
		{"animation", "CamLens", "the camera data CamLens has an action, which kiln does not import; it keeps its saved values"},
		{"animation", "LampPower", "the light data LampPower has an action, which kiln does not import; it keeps its saved values"},
		{"animation", "Glow", "the node tree of material Glow has an action, which kiln does not import; it keeps its saved values"},
		{"animation", "Sky", "the world Sky has drivers, which kiln does not import; it keeps its saved values"},
	}
	for _, w := range want {
		if !slices.Contains(sc.Warnings, w) {
			t.Errorf("no warning %+v; got %+v", w, sc.Warnings)
		}
	}
}
