package sceneimport

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/polymesh"
)

// timemodFixtures holds the fixtures of modifier stacks that change over time (testdata/gen/make_timemod_fixtures.py).
const timemodFixtures = "../../formats/blend/testdata/deform/time"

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

// TestBlendAnimatedModifiersBake reads meshes whose modifier stacks change over the scene's frames 1 to 12 through modifier properties their actions key, a Wave's height, a Displace's strength, a Hook's strength and a Mesh Cache's evaluation frame, and through a Build modifier, whose vertex count changes: the first four get a morph target per frame that moves the mesh to where Blender evaluates it, within 1e-4, and their actions are not reported; an Ocean whose time is keyed gets a morph target per frame too, though kiln's ocean is not Blender's; and the Build hangs a child per frame below its node, each drawing Blender's mesh at that frame, which the clip "simulation" shows one at a time.
func TestBlendAnimatedModifiersBake(t *testing.T) {
	data, err := os.ReadFile(timemodFixtures + "/timemod2_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	_, _, rep, bi, err := readBlend(data, os.DirFS(timemodFixtures), ".", BlendOptions{})
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range rep.Dropped {
		t.Errorf("dropped %+v", d)
	}
	js, err := os.ReadFile(timemodFixtures + "/timemod2_b52.json")
	if err != nil {
		t.Fatal(err)
	}
	var raw map[string]map[string]json.RawMessage
	if err := json.Unmarshal(js, &raw); err != nil {
		t.Fatal(err)
	}
	want := func(f int, name string) [][3]float64 {
		var ps [][3]float64
		if err := json.Unmarshal(raw[fmt.Sprint(f)][name], &ps); err != nil {
			t.Fatal(err)
		}
		return ps
	}
	for _, tc := range []struct{ object, modifier string }{{"Pulsed", "Wave"}, {"Pushed", "Displace"}, {"Pulled", "Hook"}, {"Played", "MeshCache"}, {"Sea", "Ocean"}} {
		_, d := simDraw(t, bi, tc.object)
		if d.morph == nil || len(d.morph.names) != 12 || len(d.mesh.targets) != 12 || d.morph.names[4] != tc.modifier+" 5" {
			t.Fatalf("%s: morph %+v, %d targets", tc.object, d.morph, len(d.mesh.targets))
		}
		if tc.object == "Sea" {
			// kiln seeds the ocean's waves differently from Blender, so only the motion is held.
			if tg := d.mesh.targets[11]; slices.Equal(tg.pos, d.mesh.targets[0].pos) {
				t.Errorf("Sea: the ocean does not move")
			}
			continue
		}
		for f := 1; f <= 12; f++ {
			tg := d.mesh.targets[f-1]
			nearVertices(t, fmt.Sprintf("%s frame %d", tc.object, f), func(i int) [3]float64 {
				p := d.mesh.pos[i]
				return [3]float64{p[0] + tg.pos[i][0], p[1] + tg.pos[i][1], p[2] + tg.pos[i][2]}
			}, d.mesh.points, want(f, tc.object))
		}
	}
	var n *ixNode
	for o, on := range bi.nodes {
		if o.Name == "Built" {
			n = on
		}
	}
	if n == nil || len(n.draws) != 0 || len(n.kids) != 13 || n.kids[12].name != "Built posed" {
		t.Fatalf("Built: node %+v", n)
	}
	for f := 1; f <= 12; f++ {
		k := n.kids[f-1]
		ps := want(f, "Built")
		var faces int
		if err := json.Unmarshal(raw[fmt.Sprint(f)]["Built.faces"], &faces); err != nil {
			t.Fatal(err)
		}
		if k.name != fmt.Sprintf("Built %d", f) || (len(ps) == 0) != (len(k.draws) == 0) {
			t.Fatalf("Built frame %d: child %q with %d draws, Blender %d vertices", f, k.name, len(k.draws), len(ps))
		}
		if len(k.draws) == 0 {
			continue
		}
		m := k.draws[0].mesh
		tris := 0
		for _, g := range m.groups {
			tris += len(g) / 3
		}
		if tris != 2*faces {
			t.Errorf("Built frame %d: %d triangles, Blender %d quads", f, tris, faces)
		}
		nearVertices(t, fmt.Sprintf("Built frame %d", f), func(i int) [3]float64 { return m.pos[i] }, m.points, ps)
	}
	i := slices.IndexFunc(bi.ix.clips, func(c ixClip) bool { return c.name == simClipName })
	if i < 0 {
		t.Fatal("no simulation clip")
	}
	for _, ch := range bi.ix.clips[i].channels {
		if ch.node != n.kids[4] {
			continue
		}
		// Frame 5 is the clip's ninth key: whole frames from 1 and each a thousandth of a frame before the next.
		if c := bi.ix.clips[i]; math.Abs(c.times[8]-5.0/24) > 1e-9 || ch.matrices[8] != polymesh.Identity() || ch.matrices[7] != hiddenNode {
			t.Errorf("Built 5: shown %v at %g s, hidden %v", ch.matrices[8], c.times[8], ch.matrices[7])
		}
	}
}

// TestBlendModifierInputsBake reads meshes whose modifier stacks change over the scene's frames 1 to 12 through what their modifiers read (testdata/gen/make_timemod3_fixtures.py): a Displace whose strength a driver sets from an animated empty, a Hook to an empty that only a Copy Location constraint to an animated empty moves, and a Hook to a bone of an animated armature. Each gets a morph target per frame that moves its mesh to where Blender evaluates it, within 1e-4, and nothing is reported.
func TestBlendModifierInputsBake(t *testing.T) {
	data, err := os.ReadFile(timemodFixtures + "/timemod3_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	_, _, rep, bi, err := readBlend(data, os.DirFS(timemodFixtures), ".", BlendOptions{})
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range rep.Dropped {
		t.Errorf("dropped %+v", d)
	}
	js, err := os.ReadFile(timemodFixtures + "/timemod3_b52.json")
	if err != nil {
		t.Fatal(err)
	}
	var want map[string]map[string][][3]float64
	if err := json.Unmarshal(js, &want); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ object, modifier string }{{"Driven", "Displace"}, {"Led", "Hook"}, {"Boned", "Hook"}} {
		_, d := simDraw(t, bi, tc.object)
		if d.morph == nil || len(d.morph.names) != 12 || len(d.mesh.targets) != 12 || d.morph.names[4] != tc.modifier+" 5" {
			t.Fatalf("%s: morph %+v, %d targets", tc.object, d.morph, len(d.mesh.targets))
		}
		for f := 1; f <= 12; f++ {
			tg := d.mesh.targets[f-1]
			nearVertices(t, fmt.Sprintf("%s frame %d", tc.object, f), func(i int) [3]float64 {
				p := d.mesh.pos[i]
				return [3]float64{p[0] + tg.pos[i][0], p[1] + tg.pos[i][1], p[2] + tg.pos[i][2]}
			}, d.mesh.points, want[fmt.Sprint(f)][tc.object])
		}
	}
}

// TestBlendModifierPropertiesBake reads meshes whose modifier stacks change over the scene's frames 1 to 12 through modifier properties their actions key that only the generated table of modifier fields names (testdata/gen/make_timemod4_fixtures.py): a Simple Deform's twist angle, a Cast's factor, a Solidify's thickness and a Smooth's factor each get a morph target per frame that moves the mesh to where Blender evaluates it, within 1e-4. An Ocean's keyed time is baked too, and its keyed foam coverage, which kiln's ocean does not read with the foam off, is reported by its path, alone.
func TestBlendModifierPropertiesBake(t *testing.T) {
	data, err := os.ReadFile(timemodFixtures + "/timemod4_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	_, _, rep, bi, err := readBlend(data, os.DirFS(timemodFixtures), ".", BlendOptions{})
	if err != nil {
		t.Fatal(err)
	}
	foam := 0
	for _, d := range rep.Dropped {
		if d.Kind == "animation" && d.Target == "Foamy" && strings.Contains(d.Detail, `modifiers["Ocean"].foam_coverage`) {
			foam++
			continue
		}
		t.Errorf("dropped %+v", d)
	}
	if foam != 1 {
		t.Errorf("the Ocean's foam coverage is reported %d times, want once", foam)
	}
	js, err := os.ReadFile(timemodFixtures + "/timemod4_b52.json")
	if err != nil {
		t.Fatal(err)
	}
	var want map[string]map[string][][3]float64
	if err := json.Unmarshal(js, &want); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ object, modifier string }{{"Twisted", "SimpleDeform"}, {"Cast", "Cast"}, {"Thick", "Solidify"}, {"Smoothed", "Smooth"}, {"Foamy", "Ocean"}} {
		_, d := simDraw(t, bi, tc.object)
		if d.morph == nil || len(d.morph.names) != 12 || len(d.mesh.targets) != 12 || d.morph.names[4] != tc.modifier+" 5" {
			t.Fatalf("%s: morph %+v, %d targets", tc.object, d.morph, len(d.mesh.targets))
		}
		if tc.object == "Foamy" {
			continue
		}
		for f := 1; f <= 12; f++ {
			tg := d.mesh.targets[f-1]
			nearVertices(t, fmt.Sprintf("%s frame %d", tc.object, f), func(i int) [3]float64 {
				p := d.mesh.pos[i]
				return [3]float64{p[0] + tg.pos[i][0], p[1] + tg.pos[i][1], p[2] + tg.pos[i][2]}
			}, d.mesh.points, want[fmt.Sprint(f)][tc.object])
		}
	}
}

// TestBlendCurveWarpControlsBake reads meshes whose Curve and Warp modifiers read objects that move over the scene's frames 1 to 12 (testdata/gen/make_timemod5_fixtures.py): a strip along a curve its action moves and turns, a strip its own action moves along a still curve, and a grid warped toward an empty its action moves and turns. Each gets a morph target per frame that moves its mesh to where Blender evaluates it, within 1e-4, and nothing is reported.
func TestBlendCurveWarpControlsBake(t *testing.T) {
	data, err := os.ReadFile(timemodFixtures + "/timemod5_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	_, _, rep, bi, err := readBlend(data, os.DirFS(timemodFixtures), ".", BlendOptions{})
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range rep.Dropped {
		t.Errorf("dropped %+v", d)
	}
	js, err := os.ReadFile(timemodFixtures + "/timemod5_b52.json")
	if err != nil {
		t.Fatal(err)
	}
	var want map[string]map[string][][3]float64
	if err := json.Unmarshal(js, &want); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ object, modifier string }{{"Bent", "Curve"}, {"Bent2", "Curve"}, {"Warped", "Warp"}} {
		_, d := simDraw(t, bi, tc.object)
		if d.morph == nil || len(d.morph.names) != 12 || len(d.mesh.targets) != 12 || d.morph.names[4] != tc.modifier+" 5" {
			t.Fatalf("%s: morph %+v, %d targets", tc.object, d.morph, len(d.mesh.targets))
		}
		for f := 1; f <= 12; f++ {
			tg := d.mesh.targets[f-1]
			nearVertices(t, fmt.Sprintf("%s frame %d", tc.object, f), func(i int) [3]float64 {
				p := d.mesh.pos[i]
				return [3]float64{p[0] + tg.pos[i][0], p[1] + tg.pos[i][1], p[2] + tg.pos[i][2]}
			}, d.mesh.points, want[fmt.Sprint(f)][tc.object])
		}
	}
}

// TestBlendModifierFlagsBake reads meshes whose modifier stacks change over the scene's frames 1 to 12 through boolean and enum modifier properties, which the generated table of modifier bits names, and through a modifier turned on and off (testdata/gen/make_timemod6_fixtures.py): a Displace whose direction is keyed, a Simple Deform whose method and axis are keyed, a Smooth whose X axis is keyed off and which is keyed off in the viewport for four frames, a Cast whose shape is keyed and whose Z axis a driver turns off by setting it to 0.6, and a Smooth whose iterations a driver sets to the frame over 4, both of which Blender truncates, each get a morph target per frame that moves the mesh to where Blender evaluates it, within 1e-4; a Mirror whose Y axis is keyed on doubles its vertices, so it hangs a child per frame below its node, each drawing Blender's mesh at that frame. Nothing is reported.
func TestBlendModifierFlagsBake(t *testing.T) {
	data, err := os.ReadFile(timemodFixtures + "/timemod6_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	_, _, rep, bi, err := readBlend(data, os.DirFS(timemodFixtures), ".", BlendOptions{})
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range rep.Dropped {
		t.Errorf("dropped %+v", d)
	}
	js, err := os.ReadFile(timemodFixtures + "/timemod6_b52.json")
	if err != nil {
		t.Fatal(err)
	}
	var want map[string]map[string][][3]float64
	if err := json.Unmarshal(js, &want); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ object, modifier string }{{"Directed", "Displace"}, {"Bent", "SimpleDeform"}, {"Toggled", "Smooth"}, {"Cast", "Cast"}, {"Stepped", "Smooth"}} {
		_, d := simDraw(t, bi, tc.object)
		if d.morph == nil || len(d.morph.names) != 12 || len(d.mesh.targets) != 12 || d.morph.names[4] != tc.modifier+" 5" {
			t.Fatalf("%s: morph %+v, %d targets", tc.object, d.morph, len(d.mesh.targets))
		}
		for f := 1; f <= 12; f++ {
			tg := d.mesh.targets[f-1]
			nearVertices(t, fmt.Sprintf("%s frame %d", tc.object, f), func(i int) [3]float64 {
				p := d.mesh.pos[i]
				return [3]float64{p[0] + tg.pos[i][0], p[1] + tg.pos[i][1], p[2] + tg.pos[i][2]}
			}, d.mesh.points, want[fmt.Sprint(f)][tc.object])
		}
	}
	var n *ixNode
	for o, on := range bi.nodes {
		if o.Name == "Mirrored" {
			n = on
		}
	}
	if n == nil || len(n.draws) != 0 || len(n.kids) != 13 || n.kids[12].name != "Mirrored posed" {
		t.Fatalf("Mirrored: node %+v", n)
	}
	for f := 1; f <= 12; f++ {
		k := n.kids[f-1]
		if k.name != fmt.Sprintf("Mirrored %d", f) || len(k.draws) != 1 {
			t.Fatalf("Mirrored frame %d: child %q with %d draws", f, k.name, len(k.draws))
		}
		m := k.draws[0].mesh
		nearVertices(t, fmt.Sprintf("Mirrored frame %d", f), func(i int) [3]float64 { return m.pos[i] }, m.points, want[fmt.Sprint(f)]["Mirrored"])
	}
}

// TestBlendNodeInputsBake reads meshes whose Geometry Nodes modifiers change over the scene's frames 1 to 12 through the inputs their actions key or their drivers set, by the paths Blender 5.2 keys them at (testdata/gen/make_timemod7_fixtures.py): a group moving a grid by a keyed vector times a keyed float unless a boolean, which a driver sets to 2.1 and then 0.6, flips it gets a morph target per frame that moves the mesh to where Blender evaluates it, within 1e-4; a group subdividing a grid by an integer a driver sets to the frame over 5, which Blender truncates, changes its vertex count, so it hangs a child per frame below its node, each drawing Blender's mesh at that frame. Nothing is reported.
func TestBlendNodeInputsBake(t *testing.T) {
	data, err := os.ReadFile(timemodFixtures + "/timemod7_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	_, _, rep, bi, err := readBlend(data, os.DirFS(timemodFixtures), ".", BlendOptions{})
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range rep.Dropped {
		t.Errorf("dropped %+v", d)
	}
	js, err := os.ReadFile(timemodFixtures + "/timemod7_b52.json")
	if err != nil {
		t.Fatal(err)
	}
	var want map[string]map[string][][3]float64
	if err := json.Unmarshal(js, &want); err != nil {
		t.Fatal(err)
	}
	_, d := simDraw(t, bi, "Lifted")
	if d.morph == nil || len(d.morph.names) != 12 || len(d.mesh.targets) != 12 || d.morph.names[4] != "GeometryNodes 5" {
		t.Fatalf("Lifted: morph %+v, %d targets", d.morph, len(d.mesh.targets))
	}
	for f := 1; f <= 12; f++ {
		tg := d.mesh.targets[f-1]
		nearVertices(t, fmt.Sprintf("Lifted frame %d", f), func(i int) [3]float64 {
			p := d.mesh.pos[i]
			return [3]float64{p[0] + tg.pos[i][0], p[1] + tg.pos[i][1], p[2] + tg.pos[i][2]}
		}, d.mesh.points, want[fmt.Sprint(f)]["Lifted"])
	}
	var n *ixNode
	for o, on := range bi.nodes {
		if o.Name == "Split" {
			n = on
		}
	}
	if n == nil || len(n.draws) != 0 || len(n.kids) != 13 || n.kids[12].name != "Split posed" {
		t.Fatalf("Split: node %+v", n)
	}
	for f := 1; f <= 12; f++ {
		k := n.kids[f-1]
		if k.name != fmt.Sprintf("Split %d", f) || len(k.draws) != 1 {
			t.Fatalf("Split frame %d: child %q with %d draws", f, k.name, len(k.draws))
		}
		m := k.draws[0].mesh
		nearVertices(t, fmt.Sprintf("Split frame %d", f), func(i int) [3]float64 { return m.pos[i] }, m.points, want[fmt.Sprint(f)]["Split"])
	}
}

// TestBlendMeshDataBake reads meshes whose own data their actions key: a grid whose vertices are keyed as vertices[i].co and attributes["position"].data[i].vector and one of them driven, and a cube whose edge creases and a vertex are keyed under a Subdivision Surface modifier. Each gets a morph target per frame within 1e-4 of Blender, its saved mesh is the one at frame 5, where the file was saved, and only the grid's keyed UV map is reported.
func TestBlendMeshDataBake(t *testing.T) {
	data, err := os.ReadFile(timemodFixtures + "/timemod8_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	_, _, rep, bi, err := readBlend(data, os.DirFS(timemodFixtures), ".", BlendOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Dropped) != 1 || rep.Dropped[0].Kind != "animation" || rep.Dropped[0].Target != "Moved" || !strings.Contains(rep.Dropped[0].Detail, `attributes["UVMap"].data[0].vector`) {
		t.Errorf("dropped %+v, want only Moved's UV map", rep.Dropped)
	}
	js, err := os.ReadFile(timemodFixtures + "/timemod8_b52.json")
	if err != nil {
		t.Fatal(err)
	}
	var want map[string]map[string][][3]float64
	if err := json.Unmarshal(js, &want); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"Moved", "Creased"} {
		_, d := simDraw(t, bi, name)
		if d.morph == nil || len(d.morph.names) != 12 || len(d.mesh.targets) != 12 || d.morph.names[4] != name+" 5" {
			t.Fatalf("%s: morph %+v, %d targets", name, d.morph, len(d.mesh.targets))
		}
		for f := 1; f <= 12; f++ {
			tg := d.mesh.targets[f-1]
			nearVertices(t, fmt.Sprintf("%s frame %d", name, f), func(i int) [3]float64 {
				p := d.mesh.pos[i]
				return [3]float64{p[0] + tg.pos[i][0], p[1] + tg.pos[i][1], p[2] + tg.pos[i][2]}
			}, d.mesh.points, want[fmt.Sprint(f)][name])
		}
		nearVertices(t, name+" posed", func(i int) [3]float64 { return d.mesh.pos[i] }, d.mesh.points, want["5"][name])
	}
}
