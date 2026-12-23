package blend

import (
	"os"
	"slices"
	"testing"
)

// TestUnimportedAnimationIsReported reads the animation report fixture (testdata/gen/make_animreport_fixtures.py) and checks the reader names each piece of animation it leaves out: keyed camera, light and material node data, a driven world and an active action that extrapolates by Nothing. Its NLA strips that blend in and out or animate their influence are evaluated, and not reported.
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
	for _, w := range sc.Warnings {
		if w.Target == "NlaTrack" || w.Target == "NlaTrack.001" {
			t.Errorf("NLA strip reported: %+v", w)
		}
	}
}
