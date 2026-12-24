package blendtests

import (
	"encoding/json"
	"maps"
	"math"
	"os"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneimport"
)

// TestConvertBlendCurvesObjects converts the Curves fixture of package blendhair: each Curves object becomes one LINES primitive through the points Blender evaluates its curves to, joined as Blender joins them, with the radius and the other attributes as underscore attributes and the first colour attribute as COLOR_0, Bézier and NURBS curves among them, while materials are reported, and the Geometry Nodes modifier that passes Modified's curves on is evaluated.
func TestConvertBlendCurvesObjects(t *testing.T) {
	data, err := os.ReadFile("../../../formats/blendhair/testdata/curves_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	glb, rep, err := sceneimport.ConvertBlend(data, fstest.MapFS{}, ".", sceneimport.BlendOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Curves != 18 || rep.Triangles != 0 {
		t.Errorf("report counts %d curves and %d triangles, want 18 and 0", rep.Curves, rep.Triangles)
	}
	doc, err := gltf.Load(glb, nil)
	if err != nil {
		t.Fatal(err)
	}
	// The evaluated points and the lines joining them, as curves_b52.json records them.
	want := map[string][2]int{"Hair": {75, 71}, "Poly": {7, 6}, "Mixed": {75, 72}, "Splines": {64, 60}, "Bare": {25, 24}, "Modified": {13, 12}}
	for _, n := range doc.Nodes {
		w, ok := want[n.Name]
		if !ok {
			continue
		}
		delete(want, n.Name)
		if n.Mesh < 0 || len(doc.Meshes[n.Mesh].Primitives) != 1 {
			t.Errorf("%s: no single primitive", n.Name)
			continue
		}
		p := doc.Meshes[n.Mesh].Primitives[0]
		if p.Mode != gltf.ModeLines || len(p.Positions) != w[0] || len(p.Indices) != 2*w[1] {
			t.Errorf("%s: mode %d, %d points and %d indices, want lines, %d and %d", n.Name, p.Mode, len(p.Positions), len(p.Indices), w[0], 2*w[1])
		}
		if _, ok := p.Custom["_RADIUS"]; !ok {
			t.Errorf("%s has no _RADIUS: %v", n.Name, slices.Sorted(maps.Keys(p.Custom)))
		}
		if n.Name == "Hair" {
			if got := slices.Sorted(maps.Keys(p.Custom)); !slices.Equal(got, []string{"_B", "_COL", "_ID", "_K", "_RADIUS", "_TINT", "_UV", "_W"}) || len(p.Colors0) != w[0] {
				t.Errorf("Hair: custom attributes %v and %d colours", got, len(p.Colors0))
			}
		}
	}
	if len(want) > 0 {
		t.Errorf("no lines for %v", want)
	}
	for _, d := range []struct{ kind, target, detail string }{
		{"material", "Hair", "the curves' material is left out of their glTF lines"},
	} {
		if !slices.ContainsFunc(rep.Dropped, func(x sceneimport.Drop) bool {
			return x.Kind == d.kind && x.Target == d.target && strings.Contains(x.Detail, d.detail)
		}) {
			t.Errorf("report does not drop %s %s: %+v", d.kind, d.target, rep.Dropped)
		}
	}
	for _, d := range rep.Dropped {
		if d.Target == "Modified" || d.Kind == "curves" {
			t.Errorf("report drops %+v", d)
		}
	}
}

// TestConvertBlendCurvesModifiers converts the Curves objects of package blendgeo's hairmod fixture: each draws what its Geometry Nodes modifiers make, its curves as lines through the points Blender evaluates them to, and child nodes a mesh as triangles, points as points and each instance, and none of the modifiers is reported.
func TestConvertBlendCurvesModifiers(t *testing.T) {
	data, err := os.ReadFile("../../../formats/blendgeo/testdata/curve/hairmod_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	glb, rep, err := sceneimport.ConvertBlend(data, fstest.MapFS{}, ".", sceneimport.BlendOptions{})
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range rep.Dropped {
		if d.Kind == "modifier" || d.Kind == "geometry_nodes" {
			t.Errorf("report drops %+v", d)
		}
	}
	doc, err := gltf.Load(glb, nil)
	if err != nil {
		t.Fatal(err)
	}
	modes := map[string][]gltf.PrimitiveMode{}
	kids := map[string]int{}
	byIndex := map[int]string{}
	for i, n := range doc.Nodes {
		byIndex[i] = n.Name
	}
	for _, n := range doc.Nodes {
		if n.Mesh >= 0 {
			for _, p := range doc.Meshes[n.Mesh].Primitives {
				modes[n.Name] = append(modes[n.Name], p.Mode)
			}
		}
		for _, c := range n.Children {
			if strings.HasPrefix(byIndex[c], n.Name+".instance.") {
				kids[n.Name]++
			}
		}
	}
	for name, want := range map[string][]gltf.PrimitiveMode{
		"Pass":            {gltf.ModeLines},
		"Offset":          {gltf.ModeLines},
		"Resample":        {gltf.ModeLines},
		"Stack":           {gltf.ModeLines},
		"Poly":            {gltf.ModeLines},
		"Empty":           {gltf.ModeLines},
		"ToMesh":          nil,
		"ToMesh.mesh":     {gltf.ModeTriangles},
		"ToPoints.points": {gltf.ModePoints},
		"Join":            {gltf.ModeLines},
		"Join.mesh":       {gltf.ModeTriangles},
	} {
		got := slices.Clone(modes[name])
		slices.Sort(got)
		slices.Sort(want)
		if !slices.Equal(got, want) {
			t.Errorf("%s draws primitives of modes %v, want %v", name, got, want)
		}
	}
	if kids["Instances"] != 18 {
		t.Errorf("Instances has %d instance nodes, want 18, one on each point", kids["Instances"])
	}
}

// TestConvertBlendHairParticles converts the hair particle fixture of package blendhair: each edited hair system becomes a node below its emitter drawing one LINES primitive through Blender's hair paths, in the emitter's space, while the systems kiln does not grow as Blender does are reported, and the Particle System modifier leaves the emitter's mesh as it is.
func TestConvertBlendHairParticles(t *testing.T) {
	data, err := os.ReadFile("../../../formats/blendhair/testdata/hair_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile("../../../formats/blendhair/testdata/hair_b52.json")
	if err != nil {
		t.Fatal(err)
	}
	var paths map[string][][]float64
	if err := json.Unmarshal(raw, &paths); err != nil {
		t.Fatal(err)
	}
	glb, rep, err := sceneimport.ConvertBlend(data, fstest.MapFS{}, ".", sceneimport.BlendOptions{})
	if err != nil {
		t.Fatal(err)
	}
	// Groom's 60 hairs and Fuzz's 30 on the scalp, and the 12 parent hairs each of Kids and Dyn.
	if rep.Curves != 114 {
		t.Errorf("report counts %d curves, want 114", rep.Curves)
	}
	doc, err := gltf.Load(glb, nil)
	if err != nil {
		t.Fatal(err)
	}
	// Each system's hairs, the points each hair is drawn through and the node it hangs from.
	want := map[string][3]any{"Scalp.Groom": {60, 9, "Scalp"}, "Scalp.Fuzz": {30, 5, "Scalp"}, "Kids.Kids": {12, 5, "Kids"}, "Dyn.Dyn": {12, 5, "Dyn"}}
	for i, n := range doc.Nodes {
		w, ok := want[n.Name]
		if !ok {
			continue
		}
		delete(want, n.Name)
		hairs, per := w[0].(int), w[1].(int)
		if n.Mesh < 0 || len(doc.Meshes[n.Mesh].Primitives) != 1 {
			t.Errorf("%s: no single primitive", n.Name)
			continue
		}
		p := doc.Meshes[n.Mesh].Primitives[0]
		if p.Mode != gltf.ModeLines || len(p.Positions) != hairs*per || len(p.Indices) != 2*hairs*(per-1) {
			t.Errorf("%s: mode %d, %d points and %d indices, want lines, %d and %d", n.Name, p.Mode, len(p.Positions), len(p.Indices), hairs*per, 2*hairs*(per-1))
		}
		if parent := slices.IndexFunc(doc.Nodes, func(m gltf.Node) bool { return slices.Contains(m.Children, i) }); parent < 0 || doc.Nodes[parent].Name != w[2] {
			t.Errorf("%s does not hang from %s", n.Name, w[2])
		}
		if n.Name == "Scalp.Groom" {
			// glTF's frame turns Blender's (x, y, z) to (x, z, -y).
			for k, q := range p.Positions {
				b := paths["Groom"][k/per][k%per*3:]
				if math.Abs(float64(q.X)-b[0]) > 1e-4 || math.Abs(float64(q.Y)-b[2]) > 1e-4 || math.Abs(float64(q.Z)+b[1]) > 1e-4 {
					t.Errorf("Groom point %d at %v, want Blender's %v", k, q, b[:3])
					break
				}
			}
		}
	}
	if len(want) > 0 {
		t.Errorf("no lines for %v", want)
	}
	for _, d := range []struct{ kind, target, detail string }{
		{"particles", "Scalp", `the emitter "Sparks" renders its particles as lines or paths`},
		{"particles", "Scalp", `the hair particle system "Wild" is left out: it was never edited in Particle Edit mode`},
		{"material", "Scalp", `the material of hair particle system "Groom" is left out of its glTF lines`},
		{"particles", "Kids", "grows child hairs"},
		{"simulation", "Dyn", "are not simulated"},
		{"particles", "Bent", "modifiers before it change the mesh"},
	} {
		if !slices.ContainsFunc(rep.Dropped, func(x sceneimport.Drop) bool {
			return x.Kind == d.kind && x.Target == d.target && strings.Contains(x.Detail, d.detail)
		}) {
			t.Errorf("report does not drop %s %s: %+v", d.kind, d.target, rep.Dropped)
		}
	}
	for _, x := range rep.Dropped {
		if strings.Contains(x.Detail, "particlesystem modifier") {
			t.Errorf("the Particle System modifier is reported: %+v", x)
		}
	}
}

// TestConvertBlendEmitterParticles converts the emitter fixture of package blendhair: at the frame the file was saved on, each baked emitter rendering halos becomes a node below its emitter whose child for that frame draws its living particles as glTF points at the places Blender shows them, or as spheres with -point-cloud spheres, the clip "simulation" playing the other cached frames' children, in the default rest pose, at frame 0, too, where none is alive, and what kiln does not draw as Blender does is reported.
func TestConvertBlendEmitterParticles(t *testing.T) {
	data, err := os.ReadFile("../../../formats/blendhair/testdata/particles_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile("../../../formats/blendhair/testdata/particles_b52.json")
	if err != nil {
		t.Fatal(err)
	}
	var want map[string]map[string][][]any
	if err := json.Unmarshal(raw, &want); err != nil {
		t.Fatal(err)
	}
	alive := func(name string) [][]any {
		var out [][]any
		for _, p := range want[name]["7"] {
			if p[1] == "ALIVE" {
				out = append(out, p)
			}
		}
		return out
	}
	_, rest, err := sceneimport.ConvertBlend(data, fstest.MapFS{}, ".", sceneimport.BlendOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(rest.Clips, "simulation") || slices.ContainsFunc(rest.Dropped, func(x sceneimport.Drop) bool { return x.Target == "Sparks" }) {
		t.Errorf("rest pose: clips %v, dropped %+v; want the particles played and nothing of Sparks reported", rest.Clips, rest.Dropped)
	}
	glb, rep, err := sceneimport.ConvertBlend(data, fstest.MapFS{}, ".", sceneimport.BlendOptions{Pose: sceneimport.PoseCurrent})
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(glb, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := doc.ComputeWorldMatrices(); err != nil {
		t.Fatal(err)
	}
	counts := map[string]int{}
	for _, n := range doc.Nodes {
		if n.Mesh < 0 || !strings.Contains(n.Name, ".") {
			continue
		}
		p := doc.Meshes[n.Mesh].Primitives[0]
		counts[n.Name] = len(p.Positions)
		if _, ok := p.Custom["_RADIUS"]; p.Mode != gltf.ModePoints || !ok {
			t.Errorf("%s: mode %d, custom attributes %v; want points with _RADIUS", n.Name, p.Mode, slices.Sorted(maps.Keys(p.Custom)))
		}
		for _, name := range []string{"Sparks", "Late", "Ghosts"} {
			if n.Name != name+"."+name+" 7" {
				continue
			}
			w := alive(name)
			if len(p.Positions) != len(w) {
				continue
			}
			for k, q := range p.Positions {
				// glTF's frame turns Blender's (x, y, z) to (x, z, -y).
				g := n.WorldMatrix.TransformPoint(q)
				b := []float64{w[k][3].(float64), w[k][4].(float64), w[k][5].(float64)}
				if math.Abs(float64(g.X)-b[0]) > 1e-4 || math.Abs(float64(g.Y)-b[2]) > 1e-4 || math.Abs(float64(g.Z)+b[1]) > 1e-4 {
					t.Errorf("%s particle %d at %v, want Blender's %v", name, k, g, b)
					break
				}
			}
		}
	}
	for _, name := range []string{"Sparks", "Late", "Ghosts"} {
		if got := counts[name+"."+name+" 7"]; got != len(alive(name)) {
			t.Errorf("%s: %d particles drawn, want the %d alive at frame 7", name, got, len(alive(name)))
		}
	}
	if counts["Rocks.Rocks"] != 0 {
		t.Errorf("Rocks, which renders an object it does not name, is drawn as points")
	}
	for _, d := range []struct{ kind, target, detail string }{
		{"particles", "Ghosts", "unborn or dead particles"},
		{"particles", "Drift", "random lifetimes"},
		{"particles", "Drift", "random sizes"},
	} {
		if !slices.ContainsFunc(rep.Dropped, func(x sceneimport.Drop) bool {
			return x.Kind == d.kind && x.Target == d.target && strings.Contains(x.Detail, d.detail)
		}) {
			t.Errorf("report does not drop %s %s: %+v", d.kind, d.target, rep.Dropped)
		}
	}
	if !slices.ContainsFunc(rep.Dropped, func(x sceneimport.Drop) bool { return x.Target == "Live" }) {
		t.Errorf("the unbaked emitter Live is not reported: %+v", rep.Dropped)
	}
	spheres, srep, err := sceneimport.ConvertBlend(data, fstest.MapFS{}, ".", sceneimport.BlendOptions{Pose: sceneimport.PoseCurrent, PointCloud: sceneimport.PointCloudSpheres})
	if err != nil {
		t.Fatal(err)
	}
	if srep.Points != 0 || srep.Triangles <= rep.Triangles || len(spheres) == 0 {
		t.Errorf("spheres: %d points and %d triangles, want none and more than %d", srep.Points, srep.Triangles, rep.Triangles)
	}
}

// TestConvertBlendDeformCurvesOnSurface converts the Deform Curves on Surface fixture of package blendgeo at the frame it was saved on: the hair on surfaces bent by shape keys and posed by an animated armature is drawn where Blender moves it, its first root at Blender's, and the hair on a surface without the rest position where it was groomed.
func TestConvertBlendDeformCurvesOnSurface(t *testing.T) {
	data, err := os.ReadFile("../../../formats/blendgeo/testdata/curve/hairdeform_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	// At the frame the file was saved on, where Blender evaluated the fixture, rather than at frame 0, where the armature's animation leaves it in its rest pose.
	glb, rep, err := sceneimport.ConvertBlend(data, fstest.MapFS{}, ".", sceneimport.BlendOptions{Pose: sceneimport.PoseCurrent})
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range rep.Dropped {
		if d.Kind == "modifier" || d.Kind == "geometry_nodes" {
			t.Errorf("report drops %+v", d)
		}
	}
	doc, err := gltf.Load(glb, nil)
	if err != nil {
		t.Fatal(err)
	}
	// The first root Blender evaluates for each, in the Curves object's space, Z up.
	want := map[string][3]float64{
		"HairKeyFlat":   {-0.709911584854126, -0.7574520111083984, 0.5111093521118164},
		"HairKeySmooth": {-0.7047404646873474, -0.7873066663742065, 0.4068807363510132},
		"HairPosed":     {-0.8997215032577515, -0.7210874557495117, 0.3351133167743683},
		"HairNoRest":    {-0.8556655, -0.6559111, 0.21289268},
	}
	for _, n := range doc.Nodes {
		w, ok := want[n.Name]
		if !ok || n.Mesh < 0 {
			continue
		}
		delete(want, n.Name)
		p := doc.Meshes[n.Mesh].Primitives[0].Positions[0]
		// The file is Y up: Blender's (x, y, z) is (x, z, -y).
		got := [3]float64{float64(p.X), -float64(p.Z), float64(p.Y)}
		for i := range 3 {
			if math.Abs(got[i]-w[i]) > 1e-5 {
				t.Errorf("%s: first root %v, Blender %v", n.Name, got, w)
				break
			}
		}
	}
	for name := range want {
		t.Errorf("no node draws %s", name)
	}
}

// TestConvertBlendParticleInstances converts the emitters of package blendhair's testdata/instances_b52.blend, which render their particles as an object or a collection, at the frame the file was saved on: each becomes a node <object>.<system> holding the copies Blender makes at that frame, which testdata/gen/make_instances.py records, each at Blender's world transform within 1e-4. Picked, which picks its collection's objects at random, and Varied, whose particles have random sizes the file does not keep, are reported, and Turned, which hides its emitter in renders, draws no mesh of its own.
func TestConvertBlendParticleInstances(t *testing.T) {
	data, err := os.ReadFile("../../../formats/blendhair/testdata/instances_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile("../../../formats/blendhair/testdata/instances_b52.json")
	if err != nil {
		t.Fatal(err)
	}
	var want map[string]map[string][][]any
	if err := json.Unmarshal(raw, &want); err != nil {
		t.Fatal(err)
	}
	glb, rep, err := sceneimport.ConvertBlend(data, fstest.MapFS{}, ".", sceneimport.BlendOptions{Pose: sceneimport.PoseCurrent})
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(glb, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := doc.ComputeWorldMatrices(); err != nil {
		t.Fatal(err)
	}
	for name, frames := range want {
		if name != "Picked" && name != "Varied" {
			assertCopies(t, doc, name, frames["7"])
		}
	}
	for _, d := range [][2]string{{"Picked", "at random"}, {"Varied", "random sizes"}} {
		if !slices.ContainsFunc(rep.Dropped, func(x sceneimport.Drop) bool {
			return x.Kind == "particles" && x.Target == d[0] && strings.Contains(x.Detail, d[1])
		}) {
			t.Errorf("%s is not reported as %s: %+v", d[0], d[1], rep.Dropped)
		}
	}
	// A node left with nothing to draw is left out of the GLB.
	if at := slices.IndexFunc(doc.Nodes, func(n gltf.Node) bool { return n.Name == "Turned" }); at >= 0 && doc.Nodes[at].Mesh >= 0 {
		t.Errorf("Turned, which hides its emitter in renders, draws its mesh")
	}
	if at := slices.IndexFunc(doc.Nodes, func(n gltf.Node) bool { return n.Name == "Plain" }); at < 0 || doc.Nodes[at].Mesh < 0 {
		t.Errorf("Plain, which shows its emitter, is missing or draws no mesh")
	}
}

// TestConvertBlendHairInstances converts testdata/hairinstances_b52.blend, edited hair rendered as an object or a collection, and holds the copies in each node <emitter>.<system> to the world matrices Blender instances them at.
func TestConvertBlendHairInstances(t *testing.T) {
	data, err := os.ReadFile("../../../formats/blendhair/testdata/hairinstances_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile("../../../formats/blendhair/testdata/hairinstances_b52.json")
	if err != nil {
		t.Fatal(err)
	}
	var want map[string][][]any
	if err := json.Unmarshal(raw, &want); err != nil {
		t.Fatal(err)
	}
	glb, rep, err := sceneimport.ConvertBlend(data, fstest.MapFS{}, ".", sceneimport.BlendOptions{})
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(glb, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := doc.ComputeWorldMatrices(); err != nil {
		t.Fatal(err)
	}
	for name, copies := range want {
		assertCopies(t, doc, name, copies)
	}
	for _, x := range rep.Dropped {
		if x.Kind == "particles" {
			t.Errorf("hair copies reported: %+v", x)
		}
	}
}

// assertCopies holds the children of node <name>.<name> of doc to copies, each the name of the object Blender copies, the particle it stands on and the copy's world matrix by rows, within 1e-4.
func assertCopies(t *testing.T, doc *gltf.Document, name string, copies [][]any) {
	t.Helper()
	at := slices.IndexFunc(doc.Nodes, func(n gltf.Node) bool { return n.Name == name+"."+name })
	if at < 0 {
		t.Errorf("no node %s.%s", name, name)
		return
	}
	// Copies scaled to nothing stand on particles not alive at the frame, which the clip "simulation" shows at other frames.
	var kids []int
	for _, k := range doc.Nodes[at].Children {
		w := doc.Nodes[k].WorldMatrix
		if w.TransformPoint(math3d.Vec3{X: 1}).Sub(w.TransformPoint(math3d.Vec3{})).Len() > 1e-9 {
			kids = append(kids, k)
		}
	}
	if len(kids) != len(copies) {
		t.Errorf("%s: %d copies, want %d", name, len(kids), len(copies))
		return
	}
	// glTF's frame turns Blender's (x, y, z) to (x, z, -y), the copied mesh's points and the copies' places alike.
	yUp := func(x, y, z float64) math3d.Vec3 { return math3d.Vec3{X: float32(x), Y: float32(z), Z: float32(-y)} }
	for k, w := range copies {
		n := doc.Nodes[kids[k]]
		if n.Name != w[0].(string) {
			t.Errorf("%s copy %d is of %s, want %s", name, k, n.Name, w[0])
		}
		m := func(r, c int) float64 { return w[2+4*r+c].(float64) }
		for _, v := range [][3]float64{{0, 0, 0}, {1, 0, 0}, {0, 1, 0}, {0, 0, 1}} {
			b := [3]float64{}
			for r := range 3 {
				b[r] = m(r, 0)*v[0] + m(r, 1)*v[1] + m(r, 2)*v[2] + m(r, 3)
			}
			g, e := n.WorldMatrix.TransformPoint(yUp(v[0], v[1], v[2])), yUp(b[0], b[1], b[2])
			if math.Abs(float64(g.X-e.X)) > 1e-4 || math.Abs(float64(g.Y-e.Y)) > 1e-4 || math.Abs(float64(g.Z-e.Z)) > 1e-4 {
				t.Errorf("%s copy %d takes %v to %v, want Blender's %v", name, k, v, g, e)
				break
			}
		}
	}
}
