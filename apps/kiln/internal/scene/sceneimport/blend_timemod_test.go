package sceneimport

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"slices"
	"testing"
)

// timemodFixtures holds the fixtures of modifier stacks that change over time (testdata/gen/make_timemod_fixtures.py).
const timemodFixtures = "../../formats/blend/testdata/deform"

// TestBlendTimeModifiersBakeMorphClip reads meshes whose modifier stacks change over the scene's frames 1 to 12, a Wave, a Hook to an animated empty, a Lattice whose lattice is animated, a Hook on a mesh its own action moves, a Mesh Cache playing a PC2 file, a Mesh Sequence Cache reading an Alembic archive, and Geometry Nodes reading the Scene Time and stepping a simulation zone: each gets a morph target per frame that moves its mesh to where Blender evaluates it at that frame, within 1e-4, which the clip "simulation" keys one at a time; a Wave whose speed is 0 and a Mesh Cache in Custom play mode get none, and nothing but the lattice object is reported.
func TestBlendTimeModifiersBakeMorphClip(t *testing.T) {
	data, err := os.ReadFile(timemodFixtures + "/timemod_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	_, _, rep, bi, err := readBlend(data, os.DirFS(timemodFixtures), ".", BlendOptions{})
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range rep.Dropped {
		// The lattice itself is not drawn.
		if d.Kind != "object_type" || d.Target != "Cage" {
			t.Errorf("dropped %+v", d)
		}
	}
	js, err := os.ReadFile(timemodFixtures + "/timemod_b52.json")
	if err != nil {
		t.Fatal(err)
	}
	var want map[string]map[string][][3]float64
	if err := json.Unmarshal(js, &want); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ object, modifier string }{{"Wavy", "Wave"}, {"Hooked", "Hook"}, {"Caged", "Lattice"}, {"Carried", "Hook"}, {"Cached", "MeshCache"}, {"Abc", "MeshSequenceCache"}, {"Timed", "Nodes"}, {"Simmed", "Nodes"}} {
		_, d := simDraw(t, bi, tc.object)
		if d.morph == nil || len(d.morph.names) != 12 || len(d.mesh.targets) != 12 {
			t.Fatalf("%s: morph %+v, %d targets", tc.object, d.morph, len(d.mesh.targets))
		}
		for f := 1; f <= 12; f++ {
			if name := fmt.Sprintf("%s %d", tc.modifier, f); d.morph.names[f-1] != name {
				t.Fatalf("%s: target %d is %q, want %q", tc.object, f-1, d.morph.names[f-1], name)
			}
			tg := d.mesh.targets[f-1]
			nearVertices(t, fmt.Sprintf("%s frame %d", tc.object, f), func(i int) [3]float64 {
				p := d.mesh.pos[i]
				return [3]float64{p[0] + tg.pos[i][0], p[1] + tg.pos[i][1], p[2] + tg.pos[i][2]}
			}, d.mesh.points, want[fmt.Sprint(f)][tc.object])
		}
	}
	for _, still := range []string{"Still", "Held"} {
		if _, d := simDraw(t, bi, still); d.morph != nil {
			t.Errorf("%s: morph %+v", still, d.morph)
		}
	}
	i := slices.IndexFunc(bi.ix.clips, func(c ixClip) bool { return c.name == simClipName })
	if i < 0 {
		t.Fatal("no simulation clip")
	}
	c := bi.ix.clips[i]
	if len(c.times) != 12 || math.Abs(c.times[4]-5.0/24) > 1e-9 || len(c.weights) != 8 {
		t.Fatalf("clip times %v, %d weight channels", c.times, len(c.weights))
	}
	for _, w := range c.weights {
		if v := w.values[4]; v[4] != 1 || slices.Max(append(slices.Clone(v[:4]), v[5:]...)) != 0 {
			t.Fatalf("weights at frame 5: %v", v)
		}
	}
}
