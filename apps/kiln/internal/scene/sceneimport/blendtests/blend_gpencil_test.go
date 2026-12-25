package blendtests

import (
	"encoding/json"
	"math"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendtest"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneimport"
)

// TestBlendGreasePencilMeshes converts the Grease Pencil fixture (formats/blend/testdata/gen/make_gpencil_fixtures.py): a node per key of each visible layer, shown at the scene's first frame and scaled to nothing otherwise, its strokes as tubes and its fills as polygons, in the material's colours mixed with the vertex and fill colours.
func TestBlendGreasePencilMeshes(t *testing.T) {
	data, err := os.ReadFile(blendTestdata + "gpencil/gpencil_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	glb, rep, err := sceneimport.ConvertBlend(data, fstest.MapFS{}, ".", sceneimport.BlendOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(rep.Dropped, func(d sceneimport.Drop) bool { return d.Kind == "grease_pencil" && strings.Contains(d.Detail, "tubes") }) {
		t.Errorf("no report of strokes meshed as tubes: %+v", rep.Dropped)
	}
	doc, err := gltf.Load(glb, nil)
	if err != nil {
		t.Fatal(err)
	}
	nodes := map[string]gltf.Node{}
	for _, n := range doc.Nodes {
		nodes[n.Name] = n
	}
	want := map[string]bool{"Lines frame 1": true, "Lines frame 5": false, "Lines frame 9": false, "Shapes frame 1": true, "Shapes frame 9": false}
	for name, shown := range want {
		n, ok := nodes[name]
		if !ok {
			t.Fatalf("no node %q among %v", name, keys(nodes))
		}
		if s := n.WorldMatrix.TransformDir(math3d.Vec3{X: 1}).Len(); (s > 0.5) != shown {
			t.Errorf("%s: scale %v, want shown %v", name, s, shown)
		}
	}
	for name := range nodes {
		if strings.HasPrefix(name, "Hidden") {
			t.Errorf("the hidden layer has node %q", name)
		}
	}
	prims := func(name string) map[string]gltf.Primitive {
		out := map[string]gltf.Primitive{}
		for _, p := range doc.Meshes[nodes[name].Mesh].Primitives {
			out[doc.Materials[p.Material].Name] = p
		}
		return out
	}
	// Two open strokes of 8 and 5 points: 8-sided tubes of 7 and 4 segments, two triangles a side, and two caps of 8 triangles each.
	lines := prims("Lines frame 1")
	ink, ok := lines["Ink"]
	if !ok || len(lines) != 1 {
		t.Fatalf("Lines frame 1 draws %v, want Ink", keys(lines))
	}
	if got := len(ink.Indices) / 3; got != (7+4)*16+4*8 {
		t.Errorf("Lines frame 1: %d triangles, want %d", got, (7+4)*16+4*8)
	}
	// The second stroke's first point is red at half strength over Ink's blue, in the layer's 0.75 opacity.
	if !hasColor(ink.Colors0, [4]float32{0.05 + 0.5*0.95, 0.1 + 0.5*-0.1, 0.6 + 0.5*-0.6, 0.75}) {
		t.Errorf("Lines frame 1: no vertex in red mixed over Ink at 0.75 alpha")
	}
	if m := doc.Materials[ink.Material]; m.AlphaMode != gltf.AlphaBlend {
		t.Errorf("Ink: alpha mode %v, want blend", m.AlphaMode)
	}
	shapes := prims("Shapes frame 1")
	fill, ok := shapes["Paper fill"]
	if _, stroke := shapes["Paper"]; !ok || !stroke {
		t.Fatalf("Shapes frame 1 draws %v, want Paper and Paper fill", keys(shapes))
	}
	if len(fill.Indices) != 6 || !hasColor(fill.Colors0, [4]float32{0.9, 0.6, 0.1, 0.8}) {
		t.Errorf("Shapes frame 1 fill: %d indices, colours %v; want two triangles in Paper's fill colour", len(fill.Indices), fill.Colors0)
	}
	// The square's corners, by the layer's transform (moved by (0.5, 0, 0.25), turned 30 degrees about Z, stretched 1.5 along Y) and the object's (up 1), in glTF's frame.
	c, s := math.Cos(math.Pi/6), math.Sin(math.Pi/6)
	w := nodes["Shapes frame 1"].WorldMatrix
	for _, p := range [][2]float64{{-0.4, -0.4}, {0.4, -0.4}, {0.4, 0.4}, {-0.4, 0.4}} {
		x, y := p[0], p[1]*1.5
		bx, by, bz := c*x-s*y+0.5, s*x+c*y, 0.25+1
		want := math3d.Vec3{X: float32(bx), Y: float32(bz), Z: float32(-by)}
		if !slices.ContainsFunc(fill.Positions, func(v math3d.Vec3) bool { return w.TransformPoint(v).Sub(want).Len() < 1e-5 }) {
			t.Errorf("no fill corner at %v", want)
		}
	}
	nine := prims("Shapes frame 9")["Paper fill"]
	// The stroke's own fill colour at half strength over Paper's, at its fill opacity of 0.5.
	if !hasColor(nine.Colors0, [4]float32{0.5, 0.65, 0.2, 0.4}) {
		t.Errorf("Shapes frame 9 fill: colours %v, want the stroke's fill colour mixed over Paper's", nine.Colors0)
	}
}

// hasColor reports whether cols holds c to within 1e-5.
func hasColor(cols []math3d.Vec4, c [4]float32) bool {
	return slices.ContainsFunc(cols, func(v math3d.Vec4) bool {
		return math.Abs(float64(v.X-c[0])) < 1e-5 && math.Abs(float64(v.Y-c[1])) < 1e-5 && math.Abs(float64(v.Z-c[2])) < 1e-5 && math.Abs(float64(v.W-c[3])) < 1e-5
	})
}

func keys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

// TestBlendGreasePencilClip plays the Grease Pencil fixture's keys: its clip shows each key's node from its frame until the layer's next key, swapping at once, is an active clip, and the animated layer opacity is reported.
func TestBlendGreasePencilClip(t *testing.T) {
	data, err := os.ReadFile(blendTestdata + "gpencil/gpencil_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	glb, rep, err := sceneimport.ConvertBlend(data, fstest.MapFS{}, ".", sceneimport.BlendOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(rep.ActiveClips, func(c sceneimport.ActiveClip) bool { return c.Name == "Drawing drawings" }) {
		t.Errorf("active clips %+v, want Drawing drawings", rep.ActiveClips)
	}
	if !slices.ContainsFunc(rep.Dropped, func(d sceneimport.Drop) bool {
		return d.Kind == "animation" && strings.Contains(d.Detail, `layers["Lines"].opacity`)
	}) {
		t.Errorf("the animated layer opacity is not reported: %+v", rep.Dropped)
	}
	doc, err := gltf.Load(glb, nil)
	if err != nil {
		t.Fatal(err)
	}
	var clip *gltf.Animation
	for i := range doc.Animations {
		if doc.Animations[i].Name == "Drawing drawings" {
			clip = &doc.Animations[i]
		}
	}
	if clip == nil {
		t.Fatal("no clip Drawing drawings")
	}
	// The scene plays frames 1 to 9 at 24 fps from time 0, frame f at f/24.
	shown := func(frame float64) []string {
		var out []string
		for _, s := range clip.Sample(float32(frame / 24)) {
			if s.Path == gltf.PathScale && s.Scale.Len() > 0.5 {
				out = append(out, doc.Nodes[s.Node].Name)
			}
		}
		slices.Sort(out)
		return out
	}
	for _, c := range []struct {
		frame float64
		want  []string
	}{
		{1, []string{"Lines frame 1", "Shapes frame 1"}},
		{4.99, []string{"Lines frame 1", "Shapes frame 1"}},
		{5, []string{"Lines frame 5", "Shapes frame 1"}},
		{8.99, []string{"Lines frame 5", "Shapes frame 1"}},
		{9, []string{"Lines frame 9", "Shapes frame 9"}},
	} {
		if got := shown(c.frame); !slices.Equal(got, c.want) {
			t.Errorf("frame %v shows %v, want %v", c.frame, got, c.want)
		}
	}
}

// TestBlendGreasePencilClipEnds plays the fixture from frame -2, before its layers' first keys, with their last keys, at frame 9, empty: the clip still runs over the scene's frames though it shows nothing at either end.
func TestBlendGreasePencilClipEnds(t *testing.T) {
	f := blendtest.Open(t, blendTestdata+"gpencil/gpencil_b52.blend")
	f.First(t, "Scene", nil).Set(t, "r.sfra", -2)
	last := map[*blend.Block]blendtest.Elem{}
	for _, e := range f.All("GreasePencilFrame") {
		last[e.Block()] = e
	}
	for _, e := range last {
		e.Set(t, "drawing_index", -1)
	}
	glb, _, err := sceneimport.ConvertBlend(f.Raw, fstest.MapFS{}, ".", sceneimport.BlendOptions{})
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(glb, nil)
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(doc.Animations, func(a gltf.Animation) bool { return a.Name == "Drawing drawings" })
	if i < 0 {
		t.Fatal("no clip Drawing drawings")
	}
	clip := &doc.Animations[i]
	start := float32(math.Inf(1))
	for _, ch := range clip.Channels {
		start = min(start, ch.Times[0])
	}
	if start != 0 || math.Abs(float64(clip.Duration)-11.0/24) > 1e-6 {
		t.Errorf("the clip plays from %v to %v s, want 0 to %v", start, clip.Duration, 11.0/24)
	}
	for _, x := range []float32{0, 2.9 / 24, 11.0 / 24} {
		for _, s := range clip.Sample(x) {
			if s.Path == gltf.PathScale && s.Scale.Len() > 1e-3 {
				t.Errorf("%s shows at %v s", doc.Nodes[s.Node].Name, x)
			}
		}
	}
}

// TestBlendGreasePencilModifiers converts the Grease Pencil modifier fixture (formats/blendgpmod/testdata/gen/make_gpmod_fixtures.py): the strokes are meshed after the modifiers blendgpmod evaluates, so a Mirror on X doubles them, the Noise modifier's noise changing with the frame is reported, Build is reported as not animated and a Time Offset modifier changes the keys the clip shows.
func TestBlendGreasePencilModifiers(t *testing.T) {
	data, err := os.ReadFile("../../../formats/blendgpmod/testdata/gpmod_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	glb, rep, err := sceneimport.ConvertBlend(data, fstest.MapFS{}, ".", sceneimport.BlendOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(rep.Dropped, func(d sceneimport.Drop) bool {
		return d.Kind == "modifier" && d.Target == "Noise" && strings.Contains(d.Detail, "changes its noise every 4 frames")
	}) {
		t.Errorf("no report of the Noise modifier's noise changing every 4 frames: %+v", rep.Dropped)
	}
	doc, err := gltf.Load(glb, nil)
	if err != nil {
		t.Fatal(err)
	}
	triangles := func(object string) int {
		n := 0
		for _, o := range doc.Nodes {
			if o.Name != object {
				continue
			}
			for _, c := range o.Children {
				if m := doc.Nodes[c].Mesh; m >= 0 {
					for _, p := range doc.Meshes[m].Primitives {
						n += len(p.Indices) / 3
					}
				}
			}
		}
		return n
	}
	plain, mirrored := triangles("Plain"), triangles("MirrorX")
	if plain == 0 || mirrored != 2*plain {
		t.Errorf("MirrorX draws %d triangles, want twice Plain's %d", mirrored, plain)
	}
	if !slices.ContainsFunc(rep.Dropped, func(d sceneimport.Drop) bool {
		return d.Kind == "modifier" && d.Target == "BuildSequential" && strings.Contains(d.Detail, "not animated")
	}) {
		t.Errorf("no report that the Build modifier is not animated: %+v", rep.Dropped)
	}
	// TimeReverse plays the keys at frames 1, 4, 6 and 9 backwards over the scene's frames 1 to 20: frame f shows the key at or before 20 - f.
	var clip *gltf.Animation
	for i := range doc.Animations {
		if doc.Animations[i].Name == "TimeReverse drawings" {
			clip = &doc.Animations[i]
		}
	}
	if clip == nil {
		t.Fatal("no clip TimeReverse drawings")
	}
	for _, c := range []struct {
		frame float64
		want  []string
	}{
		{1, []string{"T1 frame 9", "T2 frame 9"}},
		{12, []string{"T1 frame 6", "T2 frame 6"}},
		{15, []string{"T1 frame 4", "T2 frame 4"}},
		{19, []string{"T1 frame 1", "T2 frame 1"}},
	} {
		var got []string
		for _, s := range clip.Sample(float32(c.frame / 24)) {
			if s.Path == gltf.PathScale && s.Scale.Len() > 0.5 {
				got = append(got, doc.Nodes[s.Node].Name)
			}
		}
		slices.Sort(got)
		if !slices.Equal(got, c.want) {
			t.Errorf("TimeReverse at frame %v shows %v, want %v", c.frame, got, c.want)
		}
	}
}

// TestBlendGreasePencilLineArt imports the Line Art fixture, whose Grease Pencil layers have no keys: Line Art draws on them all the same.
func TestBlendGreasePencilLineArt(t *testing.T) {
	data, err := os.ReadFile("../../../formats/blendgpmod/testdata/lineart_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	glb, rep, err := sceneimport.ConvertBlend(data, fstest.MapFS{}, ".", sceneimport.BlendOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(rep.Dropped, func(d sceneimport.Drop) bool {
		return d.Kind == "modifier" && d.Target == "OrthoCamera" && strings.Contains(d.Detail, "orthographic camera")
	}) {
		t.Errorf("no report of the orthographic camera's depths: %+v", rep.Dropped)
	}
	doc, err := gltf.Load(glb, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, o := range doc.Nodes {
		if o.Name != "Default" {
			continue
		}
		for _, c := range o.Children {
			if k := doc.Nodes[c]; k.Name == "Lines" && k.Mesh >= 0 {
				return
			}
		}
	}
	t.Error("Default has no Lines drawn by Line Art")
}

// TestBlendGreasePencilLayerSettings converts the layer settings fixture (formats/blend/testdata/gen/make_gplayers_fixtures.py): a layer parented to an empty hangs from the empty's node and one parented to a bone from the bone's joint, so each point is where Blender puts it in the world in rest pose, posed at the saved frame and through the clips at frames 1 and 12; the tint is baked into the colours, and the holdout material's strokes and fills are left out and reported.
func TestBlendGreasePencilLayerSettings(t *testing.T) {
	data, err := os.ReadFile(blendTestdata + "gpencil/gplayers_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(blendTestdata + "gpencil/gplayers_b52.json")
	if err != nil {
		t.Fatal(err)
	}
	var g struct {
		Objects map[string][]struct {
			Name    string
			Strokes []struct{ Points [][]float64 }
		}
		World map[string]map[string][][3]float64
	}
	if err := json.Unmarshal(raw, &g); err != nil {
		t.Fatal(err)
	}
	// points are each layer's evaluated points in its own space.
	points := map[string][]math3d.Vec3{}
	for _, l := range g.Objects["Layers"] {
		for _, s := range l.Strokes {
			for _, p := range s.Points {
				// The meshes are written Y up.
				points[l.Name] = append(points[l.Name], math3d.Vec3{X: float32(p[0]), Y: float32(p[2]), Z: float32(-p[1])})
			}
		}
	}
	parents := map[string]string{"Tinted": "Layers", "OnEmpty": "Handle", "OnBone": "Tip"}
	check := func(doc *gltf.Document, state string) {
		t.Helper()
		for name, want := range g.World[state] {
			n := findGLTFNode(doc, name)
			if n == nil {
				t.Fatalf("no node %s", name)
			}
			if p := doc.Nodes[n.Parent].Name; p != parents[name] {
				t.Errorf("%s hangs from %s, want %s", name, p, parents[name])
			}
			if len(points[name]) != len(want) {
				t.Fatalf("%s: %d points, Blender %d", name, len(points[name]), len(want))
			}
			for i, w := range want {
				// Blender's Z up is glTF's Y up.
				wv := math3d.Vec3{X: float32(w[0]), Y: float32(w[2]), Z: float32(-w[1])}
				if got := n.WorldMatrix.TransformPoint(points[name][i]); got.Sub(wv).Len() > 1e-4 {
					t.Errorf("%s %s point %d: at %v, Blender %v", state, name, i, got, wv)
					break
				}
			}
		}
	}
	load := func(opts sceneimport.BlendOptions) (*gltf.Document, sceneimport.Report) {
		t.Helper()
		glb, rep, err := sceneimport.ConvertBlend(data, fstest.MapFS{}, ".", opts)
		if err != nil {
			t.Fatal(err)
		}
		doc, err := gltf.Load(glb, nil)
		if err != nil {
			t.Fatal(err)
		}
		return doc, rep
	}
	doc, _ := load(sceneimport.BlendOptions{Pose: sceneimport.PoseCurrent})
	check(doc, "1")
	doc, rep := load(sceneimport.BlendOptions{})
	check(doc, "rest")
	for _, f := range []int{1, 12} {
		for i := range doc.Animations {
			doc.Animations[i].Apply(doc, float32(f)/24)
		}
		if err := doc.ComputeWorldMatrices(); err != nil {
			t.Fatal(err)
		}
		check(doc, strconv.Itoa(f))
	}
	for _, part := range []string{"strokes", "fills"} {
		detail := "the " + part + " of material Cutter are holdouts, which cut through the strokes below them, and are left out"
		if !slices.ContainsFunc(rep.Dropped, func(d sceneimport.Drop) bool { return d.Target == "Layers" && d.Detail == detail }) {
			t.Errorf("no report %q: %+v", detail, rep.Dropped)
		}
	}
	if n := findGLTFNode(doc, "Holdout"); n != nil && n.Mesh >= 0 {
		t.Errorf("Holdout draws mesh %d, want none", n.Mesh)
	}
	// Tinted's first point: its vertex colour after the tint, from Blender's evaluated strokes, mixed over Ink's blue.
	p := g.Objects["Layers"][0].Strokes[0].Points[0]
	ink := [4]float64{0.05, 0.1, 0.6, 1}
	var want [4]float32
	for i := range 3 {
		want[i] = float32(ink[i] + p[8]*(p[5+i]-ink[i]))
	}
	want[3] = float32(p[4])
	n := findGLTFNode(doc, "Tinted")
	var cols []math3d.Vec4
	for _, pr := range doc.Meshes[n.Mesh].Primitives {
		cols = append(cols, pr.Colors0...)
	}
	if !hasColor(cols, want) {
		t.Errorf("Tinted: no vertex in the tinted colour %v", want)
	}
}

// TestBlendGreasePencilLegacy converts the legacy Grease Pencil fixture, saved by Blender 4.2 (formats/blend/testdata/gen/make_gpencil2_fixtures.py), as Blender 5.2 converts it: a node per key of each visible layer, the parented layers below the empty's node and the bone's joint, every point where 5.2 puts it in the world in rest pose.
func TestBlendGreasePencilLegacy(t *testing.T) {
	data, err := os.ReadFile(blendTestdata + "gpencil/gpencil2_b42.blend")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(blendTestdata + "gpencil/gpencil2_b42_v3.json")
	if err != nil {
		t.Fatal(err)
	}
	var g struct {
		Layers []struct {
			Name   string
			Frames []struct {
				Strokes []struct {
					Points []struct{ Position [3]float64 }
				}
			}
		}
		World map[string]map[string][][3]float64
	}
	if err := json.Unmarshal(raw, &g); err != nil {
		t.Fatal(err)
	}
	glb, rep, err := sceneimport.ConvertBlend(data, fstest.MapFS{}, ".", sceneimport.BlendOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if slices.ContainsFunc(rep.Dropped, func(d sceneimport.Drop) bool { return d.Kind == "object_type" }) {
		t.Errorf("an object is left out: %+v", rep.Dropped)
	}
	doc, err := gltf.Load(glb, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"Lines frame 1", "Lines frame 5", "Lines frame 9", "Shapes frame 1", "Shapes frame 9", "Masked", "OnEmpty", "OnBone"} {
		if findGLTFNode(doc, name) == nil {
			t.Errorf("no node %s", name)
		}
	}
	if findGLTFNode(doc, "Hidden") != nil {
		t.Error("the hidden layer has a node")
	}
	parents := map[string]string{"Lines frame 1": "Drawing2", "Shapes frame 1": "Drawing2", "OnEmpty": "Handle", "OnBone": "Tip"}
	for _, l := range g.Layers {
		name := l.Name
		if len(l.Frames) > 1 {
			name += " frame 1"
		}
		want, ok := g.World["rest"][l.Name]
		if !ok {
			continue
		}
		var n *gltf.Node
		for i := range doc.Nodes {
			if doc.Nodes[i].Name == name && doc.Nodes[doc.Nodes[i].Parent].Name == parents[name] {
				n = &doc.Nodes[i]
			}
		}
		if n == nil {
			t.Fatalf("no node %s below %s", name, parents[name])
		}
		var pts []math3d.Vec3
		for _, s := range l.Frames[0].Strokes {
			for _, p := range s.Points {
				// The meshes are written Y up.
				pts = append(pts, math3d.Vec3{X: float32(p.Position[0]), Y: float32(p.Position[2]), Z: float32(-p.Position[1])})
			}
		}
		if len(pts) != len(want) {
			t.Fatalf("%s: %d points, Blender %d", name, len(pts), len(want))
		}
		for i, w := range want {
			wv := math3d.Vec3{X: float32(w[0]), Y: float32(w[2]), Z: float32(-w[1])}
			if got := n.WorldMatrix.TransformPoint(pts[i]); got.Sub(wv).Len() > 1e-4 {
				t.Errorf("%s point %d: at %v, Blender %v", name, i, got, wv)
				break
			}
		}
	}
}
