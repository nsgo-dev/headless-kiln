package blendgeo

import (
	"encoding/json"
	"maps"
	"os"
	"reflect"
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

// TestSimulationSteadySteps evaluates the unbaked simulations of sim_b52 at each frame of a range in turn, as an import that bakes the range does: told that nothing but the frame changes, each runs its zone once a frame and gives what it gives when every frame starts anew, and starts anew at a frame before the last.
func TestSimulationSteadySteps(t *testing.T) {
	data, err := os.ReadFile("testdata/sim/sim_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	sc, err := blend.Read(data)
	if err != nil {
		t.Fatal(err)
	}
	const out = "GeometryNodeSimulationOutput"
	runs := 0
	counted := *env
	counted.Nodes = maps.Clone(env.Nodes)
	def := counted.Nodes[out]
	exec := def.Exec
	def.Exec = func(x *gn.Exec) error {
		runs++
		return exec(x)
	}
	counted.Nodes[out] = def
	var frames []int
	for f := sc.FrameStart; f < sc.FrameStart+12; f++ {
		frames = append(frames, f)
	}
	again := sc.FrameStart + 2
	frames = append(frames, again)
	for _, name := range []string{"Unbaked", "Skip", "Nested"} {
		i := slices.IndexFunc(sc.Objects, func(o *blend.Object) bool { return o.Name == name })
		if i < 0 {
			t.Fatalf("no object %s", name)
		}
		o := sc.Objects[i]
		at := func(md blend.Modifier, frame int) (*blend.Mesh, int) {
			scene := *sc
			scene.Frame, md.Scene = float64(frame), &scene
			runs = 0
			m, err := gn.EvalModifier(&counted, o, o.Mesh, md)
			if err != nil {
				t.Fatalf("%s at frame %d: %v", name, frame, err)
			}
			return m, runs
		}
		fresh := o.Modifiers[0]
		steady := fresh
		steady.Memo, steady.Steady = map[any]any{}, true
		for k, frame := range frames {
			want, all := at(fresh, frame)
			got, n := at(steady, frame)
			steps := frame - sc.FrameStart + 1
			if all != steps {
				t.Errorf("%s at frame %d: %d runs from the start, want %d", name, frame, all, steps)
			}
			if k < len(frames)-1 {
				steps = 1
			}
			if n != steps {
				t.Errorf("%s at frame %d: %d runs, want %d", name, frame, n, steps)
			}
			if !slices.Equal(got.Positions, want.Positions) || !slices.Equal(got.CornerVerts, want.CornerVerts) || !reflect.DeepEqual(got.Attributes, want.Attributes) {
				t.Errorf("%s at frame %d: the mesh differs from the one stepped from the start", name, frame)
			}
		}
	}
}
