package sceneimport

import (
	"compress/gzip"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/polymesh"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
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
		if c := bi.ix.clips[i]; math.Abs(c.times[8]-5.0/24) > 1e-9 || matrixAt(c, ch, 8) != polymesh.Identity() || matrixAt(c, ch, 7) != hiddenNode {
			t.Errorf("Built 5: shown %v at %g s, hidden %v", matrixAt(c, ch, 8), c.times[8], matrixAt(c, ch, 7))
		}
	}
}

// TestBlendAnimatedModifierBase reads meshes whose Bevel width or segments the object's action keys to values other than the saved ones at frame 0, at frame 7 or both (testdata/gen/make_modbase_fixtures.py): the mesh each draws at rest is Blender's at frame 0, where its glTF exporter takes the scene, and with -pose current Blender's at frame 7, where the file was saved, within 1e-4. The width keeps the vertex count, so its mesh draws on its node with morph targets; the segments change it, so the mesh hangs as the child "Stepped posed", its box corners patched in three segments at frame 7. Apex's bevel cannot be evaluated at the frames whose four segments of the square profile patch its four-edged apex, which only its frame children draw at rest, and that alone is reported.
func TestBlendAnimatedModifierBase(t *testing.T) {
	data, err := os.ReadFile("testdata/modbase_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	js, err := os.ReadFile("testdata/modbase_b52.json")
	if err != nil {
		t.Fatal(err)
	}
	var want map[string]map[string][][3]float64
	if err := json.Unmarshal(js, &want); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ pose, frame string }{{PoseRest, "0"}, {PoseCurrent, "7"}} {
		_, _, rep, bi, err := readBlend(data, os.DirFS("testdata"), ".", BlendOptions{Pose: tc.pose, FileName: "modbase_b52.blend"})
		if err != nil {
			t.Fatal(err)
		}
		apex := false
		for _, d := range rep.Dropped {
			if d.Target == "Apex" && d.Kind == "modifier" && strings.Contains(d.Detail, "is left out") && !apex {
				apex = true
				continue
			}
			t.Errorf("%s: dropped %+v", tc.pose, d)
		}
		if !apex {
			t.Errorf("%s: Apex's bevel at the frames kiln cannot evaluate is not reported", tc.pose)
		}
		check := func(name string, m *ixMesh) {
			t.Helper()
			ps := want[tc.frame][name]
			if slices.Max(m.points) != len(ps)-1 {
				t.Fatalf("%s at frame %s: %d vertices, Blender %d", name, tc.frame, slices.Max(m.points)+1, len(ps))
			}
			// Blender's Bevel numbers the vertices it makes otherwise than kiln's, so each vertex is matched to the nearest of Blender's.
			near := func(a, b [3]float64) bool {
				return math.Abs(a[0]-b[0]) <= 1e-4 && math.Abs(a[1]-b[1]) <= 1e-4 && math.Abs(a[2]-b[2]) <= 1e-4
			}
			for _, p := range m.pos {
				if !slices.ContainsFunc(ps, func(q [3]float64) bool { return near(p, q) }) {
					t.Fatalf("%s at frame %s: vertex %v is none of Blender's", name, tc.frame, p)
				}
			}
			for _, q := range ps {
				if !slices.ContainsFunc(m.pos, func(p [3]float64) bool { return near(p, q) }) {
					t.Fatalf("%s at frame %s: Blender's vertex %v is not drawn", name, tc.frame, q)
				}
			}
		}
		_, d := simDraw(t, bi, "Beveled")
		if d.morph == nil || len(d.mesh.targets) != 12 {
			t.Fatalf("Beveled: morph %+v", d.morph)
		}
		check("Beveled", d.mesh)
		for o, n := range bi.nodes {
			if o.Name != "Stepped" {
				continue
			}
			if len(n.kids) != 13 || n.kids[12].name != "Stepped posed" || len(n.kids[12].draws) != 1 {
				t.Fatalf("Stepped: node %+v", n)
			}
			check("Stepped", n.kids[12].draws[0].mesh)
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

// TestBlendMeshDataBake reads meshes whose own data their actions key: a grid whose vertices are keyed as vertices[i].co and attributes["position"].data[i].vector and one of them driven, and a cube whose edge creases and a vertex are keyed under a Subdivision Surface modifier. Each gets a morph target per frame within 1e-4 of Blender, its drawn mesh is the one at frame 0, where the scene is posed, rather than the one at frame 5, where the file was saved, and nothing is reported.
func TestBlendMeshDataBake(t *testing.T) {
	data, err := os.ReadFile(timemodFixtures + "/timemod8_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	_, _, rep, bi, err := readBlend(data, os.DirFS(timemodFixtures), ".", BlendOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Dropped) != 0 {
		t.Errorf("dropped %+v, want nothing", rep.Dropped)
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
		nearVertices(t, name+" posed", func(i int) [3]float64 { return d.mesh.pos[i] }, d.mesh.points, want["0"][name])
	}
}

// TestBlendNodeReadsBake reads meshes whose Geometry Nodes modifiers read objects that change over the scene's frames 1 to 12: each whose result follows them, by the space and outputs it reads and through inputs, groups, switches, collections, curves and other objects' own nodes, plays Blender's vertices at every frame, and each whose result cannot is evaluated once and keeps no targets.
func TestBlendNodeReadsBake(t *testing.T) {
	const dir = "testdata/nodereads"
	data, err := os.ReadFile(dir + "/nodereads_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	_, _, rep, bi, err := readBlend(data, os.DirFS(dir), ".", BlendOptions{})
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range rep.Dropped {
		t.Errorf("dropped %+v", d)
	}
	js, err := os.ReadFile(dir + "/nodereads_b52.json")
	if err != nil {
		t.Fatal(err)
	}
	var want map[string]map[string][][3]float64
	if err := json.Unmarshal(js, &want); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"Relative", "Input", "Nested", "Picked", "Gathered", "Followed", "Chained", "Walker", "Itself"} {
		_, d := simDraw(t, bi, name)
		if d.morph == nil || len(d.morph.names) != 12 || len(d.mesh.targets) != 12 || d.morph.names[4] != "Nodes 5" {
			t.Errorf("%s: morph %+v, %d targets", name, d.morph, len(d.mesh.targets))
			continue
		}
		nearVertices(t, name+" as posed", func(i int) [3]float64 { return d.mesh.pos[i] }, d.mesh.points, want["0"][name])
		for f := 1; f <= 12; f++ {
			tg := d.mesh.targets[f-1]
			nearVertices(t, fmt.Sprintf("%s frame %d", name, f), func(i int) [3]float64 {
				p := d.mesh.pos[i]
				return [3]float64{p[0] + tg.pos[i][0], p[1] + tg.pos[i][1], p[2] + tg.pos[i][2]}
			}, d.mesh.points, want[fmt.Sprint(f)][name])
		}
	}
	for _, name := range []string{"Place", "Pacer", "Unused", "Muted"} {
		o, d := simDraw(t, bi, name)
		if d.morph != nil {
			t.Errorf("%s: morph %+v", name, d.morph)
		}
		if names, _ := bi.timeVarying(o); len(names) > 0 {
			t.Errorf("%s: %q evaluated at every frame", name, names)
		}
		nearVertices(t, name, func(i int) [3]float64 { return d.mesh.pos[i] }, d.mesh.points, want["0"][name])
	}
}

// TestBlendMeshReadsBake reads readmesh_b52.blend (generator testdata/gen/make_readmesh_fixtures.py, Blender 5.2, saved at frame 4): meshes whose Geometry Nodes, Boolean, Array, Shrinkwrap and Surface Deform modifiers read an object with a keyed vertex or attribute, directly, through another object's nodes, in a Boolean's collection or at each step of a simulation zone, or an object whose zone steps with its own keyed vertex. Each is drawn as Blender evaluates it at frame 0 and gets a morph target per frame that takes its vertices to where Blender has them, within 1e-4, the Booleans a mesh per frame where their surface changes and their vertices held in any order, and one that reads only the object's place is not evaluated at every frame. A mesh of loose edges that changes, in its vertices' places or their number, is reported and gets nothing; one that does not is not.
func TestBlendMeshReadsBake(t *testing.T) {
	const dir = "testdata/nodereads"
	data, err := os.ReadFile(dir + "/readmesh_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	_, _, rep, bi, err := readBlend(data, os.DirFS(dir), ".", BlendOptions{})
	if err != nil {
		t.Fatal(err)
	}
	js, err := os.ReadFile(dir + "/readmesh_b52.json")
	if err != nil {
		t.Fatal(err)
	}
	var want map[string]map[string][][3]float64
	if err := json.Unmarshal(js, &want); err != nil {
		t.Fatal(err)
	}
	for name, target := range map[string]string{"Geometry": "Nodes 5", "Attribute": "Nodes 5", "Chained": "Nodes 5", "Capped": "Array 5", "Wrapped": "Shrinkwrap 5", "Bound": "Surface_Deform 5", "Stepped": "Nodes 5", "Grown": "Grown 5", "Follower": "Nodes 5"} {
		_, d := simDraw(t, bi, name)
		if d.morph == nil || len(d.morph.names) != 6 || len(d.mesh.targets) != 6 || d.morph.names[4] != target {
			t.Errorf("%s: morph %+v, %d targets", name, d.morph, len(d.mesh.targets))
			continue
		}
		for f := range 7 {
			at := func(i int) [3]float64 {
				p := d.mesh.pos[i]
				if f > 0 {
					o := d.mesh.targets[f-1].pos[i]
					p = [3]float64{p[0] + o[0], p[1] + o[1], p[2] + o[2]}
				}
				return p
			}
			nearVertices(t, fmt.Sprintf("%s frame %d", name, f), at, d.mesh.points, want[fmt.Sprint(f)][name])
		}
	}
	for _, name := range []string{"Cut", "Cuts"} {
		cutsMatch(t, name, cutShapes(t, bi, name), want)
	}
	for _, name := range []string{"Place", "Still"} {
		o, d := simDraw(t, bi, name)
		if names, _ := bi.timeVarying(o); len(names) > 0 || d.morph != nil {
			t.Errorf("%s: %q evaluated at every frame, morph %+v", name, names, d.morph)
		}
	}
	for _, name := range []string{"Wire", "Hooked", "Repeated"} {
		if _, d := simDraw(t, bi, name); d.morph != nil || len(d.mesh.pos) > 0 {
			t.Errorf("%s: %d vertices, morph %+v", name, len(d.mesh.pos), d.morph)
		}
		if !slices.ContainsFunc(rep.Dropped, func(d Drop) bool {
			return d.Kind == "simulation" && d.Target == name && strings.Contains(d.Detail, "has no faces")
		}) {
			t.Errorf("%s: its change is not reported", name)
		}
	}
	for _, d := range rep.Dropped {
		if d.Target != "Wire" && d.Target != "Hooked" && d.Target != "Repeated" {
			t.Errorf("dropped %+v", d)
		}
	}
}

// cutShapes returns where the vertices of what draws mesh object name are when the scene is posed and at each frame after that, by its morph targets or by the node of each frame.
func cutShapes(t *testing.T, bi *blendImport, name string) [][][3]float64 {
	t.Helper()
	for _, fa := range bi.fluids {
		if fa.outside == nil || fa.outside.name != name+" posed" {
			continue
		}
		out := [][][3]float64{fa.outside.draws[0].mesh.pos}
		for _, k := range fa.kids {
			out = append(out, k.draws[0].mesh.pos)
		}
		return out
	}
	_, d := simDraw(t, bi, name)
	out := [][][3]float64{d.mesh.pos}
	for _, tg := range d.mesh.targets {
		ps := slices.Clone(d.mesh.pos)
		for i, o := range tg.pos {
			ps[i] = [3]float64{ps[i][0] + o[0], ps[i][1] + o[1], ps[i][2] + o[2]}
		}
		out = append(out, ps)
	}
	return out
}

// cutsMatch holds shapes, those of object name at frame 0 and each after it (cutShapes), one for all when it does not change, to Blender's vertices want has by frame and name, in any order.
func cutsMatch(t *testing.T, name string, shapes [][][3]float64, want map[string]map[string][][3]float64) {
	t.Helper()
	if n := len(shapes); n != 7 && n != 1 {
		t.Fatalf("%s: drawn at %d frames", name, n)
	}
	for f := range 7 {
		var got, rows [][]float64
		for _, p := range shapes[min(f, len(shapes)-1)] {
			got = append(got, p[:])
		}
		for _, p := range want[fmt.Sprint(f)][name] {
			rows = append(rows, p[:])
		}
		nearRows(t, fmt.Sprintf("%s frame %d", name, f), got, rows, nil, nil)
	}
}

// TestBlendPosedReads reads posedreads_b52.blend (generator testdata/gen/make_posedreads_fixtures.py, Blender 5.2, saved at frame 4): triangles whose Geometry Nodes and hooks read a moving object, its child, a constrained object, an armature's bone, objects that follow the bone, and themselves as they move. Each is drawn where Blender's glTF exporter writes it, within 1e-4: at frame 0 by default, the bone in its pose there though its joint is at rest, and at the saved frame for -pose current.
func TestBlendPosedReads(t *testing.T) {
	const dir = "testdata/nodereads"
	data, err := os.ReadFile(dir + "/posedreads_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	js, err := os.ReadFile(dir + "/posedreads_b52.json")
	if err != nil {
		t.Fatal(err)
	}
	var want map[string]map[string][][3]float64
	if err := json.Unmarshal(js, &want); err != nil {
		t.Fatal(err)
	}
	for _, pose := range []string{PoseRest, PoseCurrent} {
		_, _, rep, bi, err := readBlend(data, os.DirFS(dir), ".", BlendOptions{Pose: pose})
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range rep.Dropped {
			t.Errorf("%s: dropped %+v", pose, d)
		}
		if len(want[pose]) != 9 {
			t.Fatalf("%s: %d meshes recorded", pose, len(want[pose]))
		}
		for name, ps := range want[pose] {
			_, d := simDraw(t, bi, name)
			nearVertices(t, pose+" "+name, func(i int) [3]float64 { return d.mesh.pos[i] }, d.mesh.points, ps)
			if (d.skin != nil) != (name == "Skinned") {
				t.Errorf("%s: %s: skin %+v", pose, name, d.skin)
			}
		}
		for o, js := range bi.joints {
			if at := js[0].m[12]; math.Abs(at-map[string]float64{PoseRest: 0, PoseCurrent: 7}[pose]) > 1e-4 {
				t.Errorf("%s: %s's joint at x %v", pose, o.Name, at)
			}
		}
	}
}

// TestBlendReadShapes reads readshape_b52.blend (generator testdata/gen/make_readshape_fixtures.py, Blender 5.2, saved at frame 4): Object Info nodes, Booleans and arrays that read tetrahedra shaped by relative, driven, absolute and pinned shape keys and by Armature modifiers, still, animated and with a B-Bone, a bone of one constrained to a mesh that reads what it poses. Each reader is where Blender evaluates it at frame 0 and at every frame of the range, within 1e-4, those that read a changing shape by a morph target or, where a Boolean's surface changes, a mesh per frame, while the tetrahedra's own drawables keep their shape keys and skins.
func TestBlendReadShapes(t *testing.T) {
	const dir = "testdata/nodereads"
	data, err := os.ReadFile(dir + "/readshape_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	_, _, rep, bi, err := readBlend(data, os.DirFS(dir), ".", BlendOptions{})
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range rep.Dropped {
		// What their own drawables leave out.
		if d.Target != "Dressed" && d.Target != "Masked" && d.Target != "Driven" && d.Target != "Kept" {
			t.Errorf("dropped %+v", d)
		}
	}
	if !slices.ContainsFunc(rep.Dropped, func(d Drop) bool {
		return d.Kind == "modifier" && d.Target == "Kept" && strings.Contains(d.Detail, "preserves volume")
	}) {
		t.Errorf("the volume the read mesh Kept loses is not reported: %+v", rep.Dropped)
	}
	js, err := os.ReadFile(dir + "/readshape_b52.json")
	if err != nil {
		t.Fatal(err)
	}
	var want map[string]map[string][][3]float64
	if err := json.Unmarshal(js, &want); err != nil {
		t.Fatal(err)
	}
	readersMatch(t, bi, want)
	for name, keys := range map[string]int{"Mixed": 3, "Keyed": 2, "Absolute": 2, "Rigged": 0, "Dressed": 1} {
		_, d := simDraw(t, bi, name)
		if n := len(d.mesh.targets); n != keys || (d.skin != nil) != (name == "Rigged" || name == "Dressed") {
			t.Errorf("%s: %d targets, want %d; skin %v", name, n, keys, d.skin != nil)
		}
	}
}

// readersMatch holds each mesh want names, by its vertices at each frame from 0 to 6, to what bi draws of it: its own vertices at frame 0, the pose bi reads the file in, and its morph targets at the others, which it has only when want's vertices move.
func readersMatch(t *testing.T, bi *blendImport, want map[string]map[string][][3]float64) {
	t.Helper()
	for name := range want["0"] {
		t.Run(name, func(t *testing.T) {
			still := reflect.DeepEqual(want["1"][name], want["6"][name])
			if strings.HasPrefix(name, "Cut") {
				shapes := cutShapes(t, bi, name)
				if still != (len(shapes) == 1) {
					t.Fatalf("drawn at %d frames", len(shapes))
				}
				cutsMatch(t, name, shapes, want)
				return
			}
			o, d := simDraw(t, bi, name)
			if names, _ := bi.timeVarying(o); still != (d.morph == nil) || still && len(names) > 0 {
				t.Fatalf("morph %+v, %q evaluated at every frame", d.morph, names)
			}
			for f := range 7 {
				var got [][3]float64
				for i, p := range d.mesh.pos {
					if f > 0 && !still {
						o := d.mesh.targets[f-1].pos[i]
						p = [3]float64{p[0] + o[0], p[1] + o[1], p[2] + o[2]}
					}
					got = append(got, p)
				}
				nearVertices(t, fmt.Sprintf("frame %d", f), func(i int) [3]float64 { return got[i] }, d.mesh.points, want[fmt.Sprint(f)][name])
			}
		})
	}
}

// TestBlendReadTargets holds to Blender, at frame 0 and at every frame, meshes whose Shrinkwrap, Mesh Deform, Surface Deform, Data Transfer and Vertex Weight Proximity modifiers read objects that a Mirror, a Subdivision, a keyed shape key, an animated armature or several of them shape (testdata/gen/make_readtarget_fixtures.py), the weights and normals two of them give the mesh by the vertices a Displace moves with them.
func TestBlendReadTargets(t *testing.T) {
	const dir = "testdata/nodereads"
	data, err := os.ReadFile(dir + "/readtarget_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	_, _, rep, bi, err := readBlend(data, os.DirFS(dir), ".", BlendOptions{})
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range rep.Dropped {
		t.Errorf("dropped %+v", d)
	}
	f, err := os.Open(dir + "/readtarget_b52.json.gz")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	z, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	var want map[string]map[string][][3]float64
	if err := json.NewDecoder(z).Decode(&want); err != nil {
		t.Fatal(err)
	}
	if len(want["0"]) != 50 {
		t.Fatalf("%d readers", len(want["0"]))
	}
	readersMatch(t, bi, want)
}

// TestSameSurface matches a box of two materials with a loose vertex, and two boxes, one of them moved, to the same with their vertices, faces and first corners in another order, and finds no match once an edge of one runs along the other diagonal or a face takes another material.
func TestSameSurface(t *testing.T) {
	box := func(at ...float32) *blend.Mesh {
		m := &blend.Mesh{FaceOffsets: []int32{0}}
		for k, dx := range at {
			for i := range 8 {
				m.Positions = append(m.Positions, [3]float32{float32(i&1) + dx, float32(i >> 1 & 1), float32(i >> 2)})
			}
			for f, vs := range [][]int32{{0, 2, 3}, {0, 3, 1}, {4, 5, 7, 6}, {0, 1, 5, 4}, {2, 6, 7, 3}, {0, 4, 6, 2}, {1, 3, 7, 5}} {
				for _, v := range vs {
					m.CornerVerts = append(m.CornerVerts, v+int32(8*k))
				}
				m.FaceOffsets = append(m.FaceOffsets, int32(len(m.CornerVerts)))
				m.MaterialIndex = append(m.MaterialIndex, int32(f/4))
			}
		}
		m.Positions = append(m.Positions, [3]float32{9, 9, 9})
		return m
	}
	// shuffled lists m's vertices and faces backwards, each face from its second corner.
	shuffled := func(m *blend.Mesh) *blend.Mesh {
		out := &blend.Mesh{Positions: slices.Clone(m.Positions), FaceOffsets: []int32{0}}
		slices.Reverse(out.Positions)
		for f := m.Faces() - 1; f >= 0; f-- {
			a, b := m.Face(f)
			for c := a; c < b; c++ {
				out.CornerVerts = append(out.CornerVerts, int32(len(m.Positions)-1)-m.CornerVerts[a+(c-a+1)%(b-a)])
			}
			out.FaceOffsets = append(out.FaceOffsets, int32(len(out.CornerVerts)))
			out.MaterialIndex = append(out.MaterialIndex, m.MaterialIndex[f])
		}
		return out
	}
	for _, tc := range []struct{ base, moved *blend.Mesh }{{box(0), box(0)}, {box(0), box(0.25)}, {box(0, 5), box(0, 5.5)}} {
		m := shuffled(tc.moved)
		verts, corners, ok := sameSurface(tc.base, m)
		if !ok {
			t.Fatal("no match")
		}
		for v, w := range verts {
			if m.Positions[w] != tc.moved.Positions[v] {
				t.Errorf("vertex %d is matched to the one at %v", v, m.Positions[w])
			}
		}
		for c, d := range corners {
			if m.CornerVerts[d] != verts[tc.base.CornerVerts[c]] {
				t.Errorf("corner %d is matched to one of another vertex", c)
			}
		}
	}
	turned := box(0)
	copy(turned.CornerVerts, []int32{0, 2, 1, 1, 2, 3})
	painted := box(0)
	painted.MaterialIndex[0] = 1
	for _, m := range []*blend.Mesh{turned, painted} {
		if _, _, ok := sameSurface(box(0), shuffled(m)); ok {
			t.Error("a different surface is matched")
		}
	}
}

// datamorphCorner is a corner of datamorph_b52.json: its vertex, position, UV in each map and colour as Blender evaluates them at a frame.
type datamorphCorner struct {
	V  int          `json:"v"`
	P  [3]float64   `json:"p"`
	UV [][2]float64 `json:"uv"`
	C  []float64    `json:"c"`
}

// nearRows reports, for what, a row of got that no row of want matches within 1e-4 and the other way around, rows of the same vertex alone matching when vertex is set.
func nearRows(t *testing.T, what string, got, want [][]float64, gotV, wantV []int) {
	t.Helper()
	near := func(a, b []float64) bool {
		if len(a) != len(b) {
			return false
		}
		for i := range a {
			if !(math.Abs(a[i]-b[i]) <= 1e-4) {
				return false
			}
		}
		return true
	}
	find := func(r []float64, v int, in [][]float64, inV []int) bool {
		for j, s := range in {
			if (inV == nil || inV[j] == v) && near(r, s) {
				return true
			}
		}
		return false
	}
	for i, r := range got {
		v := 0
		if gotV != nil {
			v = gotV[i]
		}
		if !find(r, v, want, wantV) {
			t.Errorf("%s: vertex %d has %v, which no corner Blender evaluates has", what, v, r)
		}
	}
	for i, r := range want {
		v := 0
		if wantV != nil {
			v = wantV[i]
		}
		if !find(r, v, got, gotV) {
			t.Errorf("%s: Blender's corner %d at vertex %d has %v, which no vertex has", what, i, v, r)
		}
	}
}

// TestBlendDataMorphs reads datamorph_b52.blend (generator testdata/gen/make_datamorph_fixtures.py, Blender 5.2, saved at frame 3): a grid whose mesh action keys corners of its two UV maps and of the float colour its material reads, a quad whose byte point colour is keyed linear and in sRGB, and a grid under a UV Warp modifier whose offset and rotation are keyed. Each gets a morph target per frame whose offsets take every vertex to the position, UVs and colour of its corners as Blender evaluates them at that frame, within 1e-4, the drawn mesh is the one Blender evaluates at frame 0, where the scene is posed, rather than the file's at frame 3, the vertices split where corners that share them there part later, nothing is reported, and the GLB carries the offsets as TEXCOORD_n and COLOR_0 targets.
func TestBlendDataMorphs(t *testing.T) {
	data, err := os.ReadFile("testdata/datamorph_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	_, _, rep, bi, err := readBlend(data, os.DirFS("testdata"), ".", BlendOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Dropped) != 0 {
		t.Errorf("dropped %+v, want nothing", rep.Dropped)
	}
	js, err := os.ReadFile("testdata/datamorph_b52.json")
	if err != nil {
		t.Fatal(err)
	}
	var want map[string]map[string][]datamorphCorner
	if err := json.Unmarshal(js, &want); err != nil {
		t.Fatal(err)
	}
	// blenderRows returns the corners of object name at frame f, with their positions when pos is set and V flipped as glTF writes it when flip is.
	blenderRows := func(name string, f int, pos, flip bool) ([][]float64, []int) {
		var rows [][]float64
		var vs []int
		for _, c := range want[fmt.Sprint(f)][name] {
			var r []float64
			if pos {
				r = append(r, c.P[:]...)
			}
			for _, uv := range c.UV {
				if flip {
					uv[1] = 1 - uv[1]
				}
				r = append(r, uv[0], uv[1])
			}
			rows, vs = append(rows, append(r, c.C...)), append(vs, c.V)
		}
		return rows, vs
	}
	for _, tc := range []struct {
		name, clip string
		uvs        int
		colored    bool
	}{{"Keyed", "Keyed", 2, true}, {"Bytes", "Bytes", 0, true}, {"Warped", "UVWarp", 1, false}} {
		_, d := simDraw(t, bi, tc.name)
		m := d.mesh
		if d.morph == nil || len(d.morph.names) != 6 || len(m.targets) != 6 || d.morph.names[2] != tc.clip+" 3" || len(m.uvSets)+min(1, len(m.uv)) != tc.uvs || (m.col != nil) != tc.colored {
			t.Fatalf("%s: morph %+v, %d targets, %d UV sets, colours %v", tc.name, d.morph, len(m.targets), len(m.uvSets), m.col != nil)
		}
		for f := 0; f <= 6; f++ {
			var tg ixTarget
			if f > 0 {
				tg = m.targets[f-1]
			}
			off := func(set [][2]float64, i int) [2]float64 {
				if set == nil {
					return [2]float64{}
				}
				return set[i]
			}
			var got [][]float64
			for i := range m.pos {
				var r []float64
				for k := range 3 {
					r = append(r, m.pos[i][k])
					if tg.pos != nil {
						r[k] += tg.pos[i][k]
					}
				}
				for k, set := range append([][][2]float64{m.uv}, m.uvSets...)[:tc.uvs] {
					var o [2]float64
					if k < len(tg.uv) {
						o = off(tg.uv[k], i)
					}
					r = append(r, set[i][0]+o[0], set[i][1]+o[1])
				}
				if m.col != nil {
					for k := range 4 {
						c := m.col[i][k]
						if tg.col != nil {
							c += tg.col[i][k]
						}
						r = append(r, c)
					}
				}
				got = append(got, r)
			}
			wf := f
			if f == 0 {
				// The mesh as drawn takes its own and its modifier's keyed values at frame 0, where the scene is posed, which the keys hold at frame 1's.
				wf = 1
			}
			rows, vs := blenderRows(tc.name, wf, true, false)
			nearRows(t, fmt.Sprintf("%s frame %d", tc.name, wf), got, rows, m.points, vs)
		}
	}

	glb, _, err := ConvertBlend(data, os.DirFS("testdata"), ".", BlendOptions{})
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(glb, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name    string
		uvs     int
		colored bool
	}{{"Keyed", 2, true}, {"Bytes", 0, true}, {"Warped", 1, false}} {
		ni := slices.IndexFunc(doc.Nodes, func(n gltf.Node) bool { return n.Name == tc.name })
		if ni < 0 || doc.Nodes[ni].Mesh < 0 {
			t.Fatalf("GLB: no mesh node %s", tc.name)
		}
		for pi, p := range doc.Meshes[doc.Nodes[ni].Mesh].Primitives {
			if len(p.Targets) != 6 || len(p.TexCoords) != tc.uvs || (p.Colors0 != nil) != tc.colored {
				t.Fatalf("GLB %s primitive %d: %d targets, %d UV sets, colours %v", tc.name, pi, len(p.Targets), len(p.TexCoords), p.Colors0 != nil)
			}
			for f := 1; f <= 6; f++ {
				tg := p.Targets[f-1]
				if len(tg.TexCoords) != tc.uvs || (len(tg.Colors) == 1) != tc.colored {
					t.Fatalf("GLB %s frame %d: target has %d UV sets and %d colours", tc.name, f, len(tg.TexCoords), len(tg.Colors))
				}
				var got [][]float64
				for i := range p.Positions {
					var r []float64
					for k := range tc.uvs {
						uv, o := p.TexCoords[k][i], tg.TexCoords[k][i]
						r = append(r, float64(uv.X+o.X), float64(uv.Y+o.Y))
					}
					if tc.colored {
						c, o := p.Colors0[i], tg.Colors[0][i]
						r = append(r, float64(c.X+o.X), float64(c.Y+o.Y), float64(c.Z+o.Z), float64(c.W+o.W))
					}
					got = append(got, r)
				}
				rows, _ := blenderRows(tc.name, f, false, true)
				nearRows(t, fmt.Sprintf("GLB %s frame %d", tc.name, f), got, rows, nil, nil)
			}
		}
	}
}
