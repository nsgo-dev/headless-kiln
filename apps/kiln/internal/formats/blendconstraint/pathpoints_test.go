package blendconstraint

import (
	"maps"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// TestDeformedPathsMatchBlender compares what follows the path of a curve whose modifiers move its control points with Blender at every frame, and checks that none of those modifiers is reported.
func TestDeformedPathsMatchBlender(t *testing.T) {
	matchBlender(t, "deformed_paths_b52")
	sc, _ := loadFixture(t, "deformed_paths_b52")
	for _, w := range Read(sc).Warnings {
		if strings.HasPrefix(w.Target, "path_") {
			t.Errorf("%s: %s", w.Target, w.Detail)
		}
	}
}

// TestDeformedPathWarnings checks that a modifier left out of a curve's path, here a hook to a bone its armature's pose lacks, and one with driven settings are each reported once, however many constraints follow the curve.
func TestDeformedPathWarnings(t *testing.T) {
	sc, _ := loadFixture(t, "deformed_paths_b52")
	for _, o := range sc.Objects {
		switch o.Name {
		case "path_hooks_rig":
			o.PoseMats = map[string]blend.Mat4{}
		case "path_wave_c":
			o.Anim = &blend.AnimData{Drivers: []*blend.FCurve{{Path: `modifiers["Wave"].height`}}}
		}
	}
	got := map[string]int{}
	for _, w := range Read(sc).Warnings {
		for _, part := range []string{"is left out of the path", "animated or driven settings"} {
			if strings.Contains(w.Detail, part) {
				got[w.Target+": "+part]++
			}
		}
	}
	want := map[string]int{"path_hooks_c: is left out of the path": 1, "path_wave_c: animated or driven settings": 1}
	if !maps.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}
