package cmdsn

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/fx/snowcover"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func runSnow(t *testing.T, args ...string) (SnowResult, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := Run(append([]string{"snow", "-json"}, args...), strings.NewReader(""), &stdout, &stderr)
	var doc SnowResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("snow %v: %v\n%s\n%s", args, err, stdout.String(), stderr.String())
	}
	if code != ExitOK || !doc.OK {
		t.Fatalf("snow %v: exit %d %s\n%s", args, code, doc.Error, stderr.String())
	}
	return doc, stdout.String()
}

func loadModel(t *testing.T, path string) *sceneclothedit1.Scene {
	t.Helper()
	abs, err := filepath.Abs(path)
	if err != nil {
		t.Fatal(err)
	}
	sc, _, err := sceneclothedit1.LoadModelFS(os.DirFS(filepath.Dir(abs)), filepath.Base(abs), scenecore2.ImportOptions{})
	if err != nil {
		t.Fatal(err)
	}
	return sc
}

// drawnNodes maps the name of each node that draws to its drawable.
func drawnNodes(sc *sceneclothedit1.Scene) map[string]*scenemodel.Drawable {
	out := map[string]*scenemodel.Drawable{}
	for _, d := range sc.Built.Drawables {
		out[d.Node.Name] = d
	}
	return out
}

func TestSnowCLIModel(t *testing.T) {
	dir := t.TempDir()
	in := snowTestBoxGLB(t, dir, "crate.glb", 1, 0.5, 1, math3d.Vec4{X: 0.5, Y: 0.3, Z: 0.2, W: 1})
	out := filepath.Join(dir, "crate-snow.glb")
	doc, _ := runSnow(t, in, "-o", out)
	if doc.Output != out || doc.Material != "snow" || doc.Triangles == 0 || doc.Edge <= 0 {
		t.Fatalf("report %+v", doc)
	}
	if math.Abs(doc.ReceivingArea-1) > 0.05 || doc.OccludedFraction > 0.01 || doc.MaxThickness <= 0 || doc.MaxThickness > snowcover.DefaultThickness*(1+snowcover.DefaultNoise) {
		t.Fatalf("stats %+v", doc.Stats)
	}
	sc := loadModel(t, out)
	if nodes := drawnNodes(sc); len(nodes) != 2 || nodes["snow"] == nil || nodes["box"] == nil {
		t.Fatalf("nodes %v", nodes)
	} else {
		w := nodes["snow"].Node.WorldMatrix()
		for _, p := range nodes["snow"].Parts[0].Mesh.Positions {
			if q := w.TransformPoint(p); q.Y < 0.25-0.1*snowcover.DefaultThickness-snowcover.DefaultLip/2-1e-4 {
				t.Fatalf("snow vertex %v below the crate's top", q)
			}
		}
		if m := nodes["snow"].Parts[0].Material; m.Roughness != 0.7 || m.Metallic != 0 || m.Subsurface.Amount != 0.35 {
			t.Fatalf("material %+v", m)
		}
	}

	// The same input writes the same bytes.
	again := filepath.Join(dir, "again.glb")
	runSnow(t, in, "-o", again)
	a, _ := os.ReadFile(out)
	b, _ := os.ReadFile(again)
	if !bytes.Equal(a, b) {
		t.Fatal("two runs wrote different bytes")
	}

	only := filepath.Join(dir, "moss.glb")
	m, _ := runSnow(t, in, "-material", "moss", "-only", "-o", only)
	if m.Material != "moss" || m.MaxThickness > 0.015*(1+snowcover.DefaultNoise) {
		t.Fatalf("moss report %+v", m)
	}
	if nodes := drawnNodes(loadModel(t, only)); len(nodes) != 1 || nodes["moss"] == nil {
		t.Fatalf("-only nodes %v", nodes)
	}

	var stdout, stderr bytes.Buffer
	if code := Run([]string{"snow", in, "-o", filepath.Join(dir, "text.glb")}, strings.NewReader(""), &stdout, &stderr); code != ExitOK || !strings.Contains(stdout.String(), "text.glb (snow on ") {
		t.Fatalf("exit %d: %s%s", code, stdout.String(), stderr.String())
	}
	for _, args := range [][]string{
		{in, "-material", "slush"},
		{in, "-dir", "0,0,0"},
		{in, "-angle", "95"},
		{in, "-color", "white"},
		{in, "-o", filepath.Join(dir, "x.obj")},
	} {
		stdout.Reset()
		stderr.Reset()
		if code := Run(append([]string{"snow"}, args...), strings.NewReader(""), &stdout, &stderr); code != ExitUsage {
			t.Errorf("snow %v: exit %d, want %d", args, code, ExitUsage)
		}
	}
}

func TestSnowCLIScene(t *testing.T) {
	dir := t.TempDir()
	snowTestBoxGLB(t, dir, "crate.glb", 0.5, 0.5, 0.5, math3d.Vec4{X: 0.5, Y: 0.3, Z: 0.2, W: 1})
	snowTestBoxGLB(t, dir, "roof.glb", 3, 0.1, 3, math3d.Vec4{X: 0.4, Y: 0.4, Z: 0.4, W: 1})
	in := filepath.Join(dir, "yard.scene.yaml")
	scene := `version: 4
layers:
  - name: main
    objects:
      - id: crate
        model: crate.glb
        "y": 0.25
      - id: roof
        model: roof.glb
        "y": 1.5
      - id: block
        model: crate.glb
        x: 3
        "y": 0.25
        scaleX: 2
`
	if err := os.WriteFile(in, []byte(scene), 0o644); err != nil {
		t.Fatal(err)
	}
	doc, _ := runSnow(t, in)
	want := filepath.Join(dir, "yard-snow.scene.yaml")
	if doc.Output != want || len(doc.Objects) != 3 {
		t.Fatalf("report %+v", doc)
	}
	byID := map[string]SnowObject{}
	for _, o := range doc.Objects {
		byID[o.Object] = o
	}
	if c := byID["crate"]; c.Model != "" || c.Triangles != 0 || c.OccludedFraction < 0.99 {
		t.Fatalf("the crate under the roof: %+v", c)
	}
	for _, id := range []string{"roof", "block"} {
		if o := byID[id]; o.Model != filepath.Join(dir, "yard-snow."+id+".glb") || o.Triangles == 0 {
			t.Fatalf("%s: %+v", id, o)
		}
	}

	raw, err := os.ReadFile(want)
	if err != nil {
		t.Fatal(err)
	}
	sdoc, err := sceneformat.ParseWith(raw, sceneformat.ParseOptions{File: want})
	if err != nil {
		t.Fatal(err)
	}
	children := map[string]string{}
	var top []string
	for _, o := range sdoc.Layers[0].Objects {
		top = append(top, o.ID)
		for _, ch := range o.Children {
			children[o.ID] = ch.ID + " " + ch.Model
		}
	}
	// The block is scaled unevenly, so its shell is its sibling rather than a sheared child.
	if len(children) != 1 || children["roof"] != "roof_snow yard-snow.roof.glb" || strings.Join(top, " ") != "crate roof block block_snow" || sdoc.Layers[0].Objects[3].Model != "yard-snow.block.glb" {
		t.Fatalf("children %v, top level %v", children, top)
	}

	// The shells land on their objects in the written scene, and the written scene loads without warnings.
	sc, ds, err := sceneclothedit1.Load(want, scenecore2.LoadOptions{})
	if err != nil || len(ds) != 0 {
		t.Fatalf("%v %v", err, ds)
	}
	if m := sceneclothedit3.ObjectWorldMesh(sc, "roof_snow"); len(m.Verts) == 0 {
		t.Fatal("roof_snow draws nothing")
	} else {
		for _, v := range m.Verts {
			if v[1] < 1.55-0.1*snowcover.DefaultThickness-snowcover.DefaultLip/2-1e-4 {
				t.Fatalf("roof_snow vertex %v is below the roof's top", v)
			}
		}
	}
	m := sceneclothedit3.ObjectWorldMesh(sc, "block_snow")
	if len(m.Verts) == 0 {
		t.Fatal("block_snow draws nothing")
	}
	reach := snowcover.DefaultLip + 2*doc.Edge
	for _, v := range m.Verts {
		if v[1] < 0.5-0.1*snowcover.DefaultThickness-snowcover.DefaultLip/2-1e-4 || v[0] < 2.5-reach || v[0] > 3.5+reach || math.Abs(v[2]) > 0.25+reach {
			t.Fatalf("block_snow vertex %v is off the block's top", v)
		}
	}

	// A second run leaves the shells it finds alone.
	next := filepath.Join(dir, "yard-snow2.scene.yaml")
	d2, _ := runSnow(t, want, "-o", next)
	skipped := 0
	for _, o := range d2.Objects {
		if o.Skipped != "" {
			skipped++
		}
	}
	if skipped != 4 {
		t.Fatalf("second run %+v", d2.Objects)
	}

	var stdout, stderr bytes.Buffer
	for _, args := range [][]string{
		{in, "-only"},
		{in, "-o", filepath.Join(dir, "sub", "x.scene.yaml")},
		{in, "-o", in},
	} {
		stdout.Reset()
		stderr.Reset()
		if code := Run(append([]string{"snow"}, args...), strings.NewReader(""), &stdout, &stderr); code != ExitUsage {
			t.Errorf("snow %v: exit %d, want %d", args, code, ExitUsage)
		}
	}
}

// TestSnowCLICSGPrimitive covers a CSG primitive, which takes no children, and a CSG combiner, which does: the primitive's shell is its sibling and lies on its top.
func TestSnowCLICSGPrimitive(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "yard.scene.yaml")
	scene := `version: 4
layers:
  - name: main
    objects:
      - id: yard
        x: 1
        children:
          - id: bench
            "y": 0.5
            csg: {shape: box, size: [2, 1, 1]}
      - id: arch
        x: 5
        csg: {}
        children:
          - id: wall
            csg: {shape: box, size: [2, 2, 1]}
          - id: gate
            csg: {shape: box, op: subtract, size: [1, 1, 2]}
`
	if err := os.WriteFile(in, []byte(scene), 0o644); err != nil {
		t.Fatal(err)
	}
	doc, _ := runSnow(t, in)
	raw, err := os.ReadFile(doc.Output)
	if err != nil {
		t.Fatal(err)
	}
	sdoc, err := sceneformat.ParseWith(raw, sceneformat.ParseOptions{File: doc.Output})
	if err != nil {
		t.Fatal(err)
	}
	ids := func(objs []sceneformat.ObjectDoc) string {
		var out []string
		for _, o := range objs {
			out = append(out, o.ID)
		}
		return strings.Join(out, " ")
	}
	objs := sdoc.Layers[0].Objects
	if ids(objs) != "yard arch" || ids(objs[0].Children) != "bench bench_snow" || ids(objs[1].Children) != "wall gate arch_snow" {
		t.Fatalf("written objects %q, in yard %q, in arch %q", ids(objs), ids(objs[0].Children), ids(objs[1].Children))
	}

	sc, ds, err := sceneclothedit1.Load(doc.Output, scenecore2.LoadOptions{})
	if err != nil || len(ds) != 0 {
		t.Fatalf("%v %v", err, ds)
	}
	m := sceneclothedit3.ObjectWorldMesh(sc, "bench_snow")
	if len(m.Verts) == 0 {
		t.Fatal("bench_snow draws nothing")
	}
	reach := snowcover.DefaultLip + 2*doc.Edge
	for _, v := range m.Verts {
		if v[1] < 1-0.1*snowcover.DefaultThickness-snowcover.DefaultLip/2-1e-4 || math.Abs(v[0]-1) > 1+reach || math.Abs(v[2]) > 0.5+reach {
			t.Fatalf("bench_snow vertex %v is off the bench's top", v)
		}
	}
}

// TestSnowCLISceneFailureLeavesNoFiles writes the new scene where a directory stands, after its shells, and checks the shells are taken back, apart from a file that was there before.
func TestSnowCLISceneFailureLeavesNoFiles(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "yard.scene.yaml")
	scene := `version: 4
layers:
  - name: main
    objects:
      - id: bench
        csg: {shape: box, size: [2, 1, 1]}
      - id: table
        x: 5
        csg: {shape: box, size: [2, 1, 1]}
`
	if err := os.WriteFile(in, []byte(scene), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "yard-snow.table.glb"), []byte("older"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "yard-snow.scene.yaml", "full"), 0o755); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"snow", in}, strings.NewReader(""), &stdout, &stderr); code != ExitFailed {
		t.Fatalf("exit %d, want %d: %s%s", code, ExitFailed, stdout.String(), stderr.String())
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	if got := strings.Join(names, " "); got != "yard-snow.scene.yaml yard-snow.table.glb yard.scene.yaml" {
		t.Fatalf("a failing run left %s", got)
	}
}

func snowTestBoxGLB(t *testing.T, dir, name string, w, h, d float32, color math3d.Vec4) string {
	t.Helper()
	hx, hy, hz := w*0.5, h*0.5, d*0.5
	type face struct {
		n     math3d.Vec3
		verts [4]math3d.Vec3
	}
	faces := []face{
		{math3d.Vec3{Z: 1}, [4]math3d.Vec3{{X: -hx, Y: -hy, Z: hz}, {X: hx, Y: -hy, Z: hz}, {X: hx, Y: hy, Z: hz}, {X: -hx, Y: hy, Z: hz}}},
		{math3d.Vec3{Z: -1}, [4]math3d.Vec3{{X: hx, Y: -hy, Z: -hz}, {X: -hx, Y: -hy, Z: -hz}, {X: -hx, Y: hy, Z: -hz}, {X: hx, Y: hy, Z: -hz}}},
		{math3d.Vec3{X: 1}, [4]math3d.Vec3{{X: hx, Y: -hy, Z: hz}, {X: hx, Y: -hy, Z: -hz}, {X: hx, Y: hy, Z: -hz}, {X: hx, Y: hy, Z: hz}}},
		{math3d.Vec3{X: -1}, [4]math3d.Vec3{{X: -hx, Y: -hy, Z: -hz}, {X: -hx, Y: -hy, Z: hz}, {X: -hx, Y: hy, Z: hz}, {X: -hx, Y: hy, Z: -hz}}},
		{math3d.Vec3{Y: 1}, [4]math3d.Vec3{{X: -hx, Y: hy, Z: hz}, {X: hx, Y: hy, Z: hz}, {X: hx, Y: hy, Z: -hz}, {X: -hx, Y: hy, Z: -hz}}},
		{math3d.Vec3{Y: -1}, [4]math3d.Vec3{{X: -hx, Y: -hy, Z: -hz}, {X: hx, Y: -hy, Z: -hz}, {X: hx, Y: -hy, Z: hz}, {X: -hx, Y: -hy, Z: hz}}},
	}

	positions := make([]math3d.Vec3, 0, 24)
	normals := make([]math3d.Vec3, 0, 24)
	indices := make([]uint32, 0, 36)
	for _, f := range faces {
		base := uint32(len(positions))
		for i := range 4 {
			positions = append(positions, f.verts[i])
			normals = append(normals, f.n)
		}
		indices = append(indices, base, base+1, base+2, base, base+2, base+3)
	}

	root := scene3d.NewNode("root")
	n := scene3d.NewNode("box")
	n.SetParent(root, false)

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"box": n},
		Drawables: []*scenemodel.Drawable{{
			Node:   n,
			Object: "box",
			Parts: []scenemodel.Part{{
				MeshID:     1,
				MaterialID: 1,
				Material: scenemodel.Material{
					Name:      name,
					BaseColor: color,
					Roughness: 0.6,
				},
				Mesh: render3d.Mesh{
					Positions: positions,
					Normals:   normals,
					Indices:   indices,
				},
			}},
		}},
		Meshes:    1,
		Materials: 1,
	}

	b, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		t.Fatalf("ExportGLB(%s): %v", name, err)
	}
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, b, 0o644); err != nil {
		t.Fatalf("WriteFile(%s): %v", p, err)
	}
	return p
}
