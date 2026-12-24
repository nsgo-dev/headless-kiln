package blendgeo

import (
	"encoding/json"
	"maps"
	"os"
	"slices"
	"strconv"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gn"
)

// TestSimulationNodes holds simulation zones, stepped and read from bakes packed in the .blend and on disk, and Bake nodes to Blender's frame 24.
func TestSimulationNodes(t *testing.T) {
	checkFixture(t, "sim/sim_b52", func(string, string) float64 { return 1e-4 })
}

// TestSimulationPassThrough holds to Blender, at frame 0 before the zone starts and at frames 1, 2 and 5, a simulation zone that passes its geometry through and one whose Delta Time is linked to Skip and whose geometry output is unlinked, which gives the input geometry before the start frame and nothing from it on.
func TestSimulationPassThrough(t *testing.T) {
	data, err := os.ReadFile("testdata/sim/simpass_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile("testdata/sim/simpass_b52.json")
	if err != nil {
		t.Fatal(err)
	}
	var want struct {
		Frames map[string]map[string]*geomTruth `json:"frames"`
	}
	if err := json.Unmarshal(raw, &want); err != nil {
		t.Fatal(err)
	}
	sc, err := blend.Read(data)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range slices.Sorted(maps.Keys(want.Frames)) {
		frame, err := strconv.Atoi(f)
		if err != nil {
			t.Fatal(err)
		}
		sc.Frame = float64(frame)
		seen := 0
		for _, o := range sc.Objects {
			w := want.Frames[f][o.Name]
			if w == nil || o.Mesh == nil || len(o.Modifiers) != 1 {
				continue
			}
			g, err := gn.EvalModifierGeometry(env, o, o.Mesh, o.Modifiers[0])
			if err != nil {
				t.Fatalf("frame %d %s: %v", frame, o.Name, err)
			}
			compareGeometry(t, "frame "+f+" "+o.Name+": ", g, w)
			seen++
		}
		if seen != len(want.Frames[f]) {
			t.Errorf("frame %d: %d objects evaluated, Blender recorded %d", frame, seen, len(want.Frames[f]))
		}
	}
}
