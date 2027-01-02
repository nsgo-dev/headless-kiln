package cmdf

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// furBall writes NSGo Game's built-in sphere, 1 m across with UVs, as a .glb.
func furBall(t *testing.T, path string) {
	t.Helper()
	m, err := scenemodel.PrimitiveMesh(sceneformat.MeshSphere)
	if err != nil {
		t.Fatal(err)
	}
	root := scene3d.NewNode("main")
	node := scene3d.NewNode("ball")
	if err := root.AddChild(node); err != nil {
		t.Fatal(err)
	}
	b := &scenemodel.Built{
		Layers:    map[string]*scene3d.Node{"main": root},
		Objects:   map[string]*scene3d.Node{"ball": node},
		Drawables: []*scenemodel.Drawable{{Node: node, Object: "ball", Parts: []scenemodel.Part{{Mesh: m, Material: scenemodel.Material{Name: "skin", BaseColor: math3d.Vec4{X: 0.8, Y: 0.6, Z: 0.5, W: 1}, Roughness: 0.6}}}}},
		Meshes:    1,
		Materials: 1,
	}
	glb, _, err := sceneexportglb.ExportGLB(b, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, glb, 0o644); err != nil {
		t.Fatal(err)
	}
}

// furGLTF decodes the JSON chunk of a .glb.
func furGLTF(t *testing.T, data []byte) (g struct {
	Materials []struct {
		AlphaMode   string   `json:"alphaMode"`
		AlphaCutoff *float64 `json:"alphaCutoff"`
		DoubleSided bool     `json:"doubleSided"`
		PBR         struct {
			BaseColorTexture *struct{} `json:"baseColorTexture"`
		} `json:"pbrMetallicRoughness"`
	} `json:"materials"`
	Images []json.RawMessage `json:"images"`
}) {
	t.Helper()
	if len(data) < 20 || string(data[:4]) != "glTF" {
		t.Fatal("not a .glb")
	}
	n := binary.LittleEndian.Uint32(data[12:16])
	if err := json.Unmarshal(data[20:20+n], &g); err != nil {
		t.Fatal(err)
	}
	return g
}

func runFur(t *testing.T, args ...string) (int, FurResult, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := Run(append([]string{"fur"}, append(args, "-json")...), nil, &stdout, &stderr)
	var doc FurResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("fur %v: exit %d, stdout not one JSON document: %v\n%s\n%s", args, code, err, stdout.String(), stderr.String())
	}
	return code, doc, stderr.String()
}

func hasCode(ds []diag.Diagnostic, code string) bool {
	for _, d := range ds {
		if d.Code == code {
			return true
		}
	}
	return false
}

func TestFurShellsGLB(t *testing.T) {
	dir := t.TempDir()
	ball := filepath.Join(dir, "ball.glb")
	furBall(t, ball)
	out := filepath.Join(dir, "ball-fur.glb")
	code, doc, stderr := runFur(t, ball, "-format", "layers", "-o", out, "-shells", "8", "-tex-size", "64", "-comb", "0,0,1", "-gravity", "0.3", "-seed", "7")
	if code != ExitOK || !doc.OK {
		t.Fatalf("exit %d %+v\n%s", code, doc, stderr)
	}
	if doc.Shells != 8 || doc.Triangles != 9*doc.SourceTriangles || len(doc.Coverage) != 8 {
		t.Fatalf("%d shells, %d of %d source triangles, %d coverages", doc.Shells, doc.Triangles, doc.SourceTriangles, len(doc.Coverage))
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	g := furGLTF(t, data)
	if len(g.Materials) != 9 || len(g.Images) != 8 {
		t.Fatalf("%d materials and %d images, want 9 and 8", len(g.Materials), len(g.Images))
	}
	for i, m := range g.Materials {
		if i == 0 {
			if m.AlphaMode != "" && m.AlphaMode != "OPAQUE" {
				t.Fatalf("the base is %s", m.AlphaMode)
			}
			continue
		}
		if m.AlphaMode != "MASK" || !m.DoubleSided || m.AlphaCutoff == nil || *m.AlphaCutoff != 0.5 || m.PBR.BaseColorTexture == nil {
			t.Fatalf("shell material %d: %s, double-sided %t, cutoff %v", i, m.AlphaMode, m.DoubleSided, m.AlphaCutoff)
		}
	}

	// The same seed writes the same bytes.
	again := filepath.Join(dir, "again.glb")
	if code, _, stderr := runFur(t, ball, "-format", "layers", "-o", again, "-shells", "8", "-tex-size", "64", "-comb", "0,0,1", "-gravity", "0.3", "-seed", "7"); code != ExitOK {
		t.Fatalf("exit %d\n%s", code, stderr)
	}
	data2, err := os.ReadFile(again)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(data, data2) {
		t.Fatal("two runs of one seed wrote different .glb files")
	}

	// A tight budget warns.
	code, doc, _ = runFur(t, ball, "-format", "layers", "-o", again, "-shells", "8", "-tex-size", "64", "-budget", "100")
	if code != ExitOK || !hasCode(doc.Diagnostics, diag.CodeFurOverBudget) {
		t.Fatalf("a 100 triangle budget: exit %d %+v", code, doc.Diagnostics)
	}
}

func TestFurNSGoModel(t *testing.T) {
	dir := t.TempDir()
	ball := filepath.Join(dir, "ball.glb")
	furBall(t, ball)
	out := filepath.Join(dir, "game", "fox.scene.yaml")
	code, doc, stderr := runFur(t, ball, "-format", "nsgo", "-o", out, "-shells", "8", "-tex-size", "64", "-density", "2", "-length", "0.05", "-comb", "1,0,0", "-lod-distance", "12")
	if code != ExitOK || !doc.OK {
		t.Fatalf("exit %d %+v\n%s", code, doc, stderr)
	}
	if hasCode(doc.Diagnostics, diag.CodeFurUnmapped) || hasCode(doc.Diagnostics, diag.CodeFurCountClamped) {
		t.Fatalf("diagnostics %+v, want none: -comb carries over", doc.Diagnostics)
	}
	if doc.FurCount != doc.Strands || doc.FurCount < 50000 || doc.FurCount > 70000 {
		t.Fatalf("%d strands of %d, want about 2/cm² over π m²", doc.FurCount, doc.Strands)
	}
	raw, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	sdoc, err := sceneformat.ParseWith(raw, sceneformat.ParseOptions{File: out})
	if err != nil {
		t.Fatal(err)
	}
	built, err := scenemodel.Build(sdoc, scene3d.NewNode("root"), scenemodel.NewAssets(os.DirFS(filepath.Dir(out))))
	if err != nil {
		t.Fatal(err)
	}
	if len(built.Furs) != 1 || built.Furs[0].Strands.Count() != doc.FurCount || built.Furs[0].Object != "fox" {
		t.Fatalf("built %d furs", len(built.Furs))
	}
	if f := sdoc.Layers[0].Objects[0].Fur; f == nil || f.Comb != (sceneformat.FurComb{1, 0, 0}) || f.CombSpace != "" {
		t.Fatalf("fur %+v, want -comb 1,0,0 in object space", f)
	}
	if vr := built.Furs[0].VisibilityRange; vr.End != 12 || vr.Begin != 0 {
		t.Fatalf("the strands are seen over %+v, want up to 12 m", vr)
	}
	var shells *scenemodel.Drawable
	for _, d := range built.Drawables {
		if d.Object == "fox_fur_shells" {
			shells = d
		}
	}
	if shells == nil || len(shells.Parts) != 9 || shells.VisibilityRange.Begin != 12 {
		t.Fatalf("the shells object is missing or wrong: %+v", shells)
	}
	if shells.Parts[1].Material.AlphaMode.String() == shells.Parts[0].Material.AlphaMode.String() || shells.Parts[1].Material.BaseColorTexture == nil {
		t.Fatal("the shells lost their masks in NSGo Game")
	}

	// A dense groom clamps the strands and says so; -lod-distance 0 writes them alone.
	code, doc, stderr = runFur(t, ball, "-format", "nsgo", "-o", out, "-shells", "8", "-tex-size", "64", "-density", "100", "-lod-distance", "0")
	if code != ExitOK || !hasCode(doc.Diagnostics, diag.CodeFurCountClamped) || doc.FurCount != sceneformat.MaxFurCount || doc.ShellModel != "" {
		t.Fatalf("exit %d %+v\n%s", code, doc, stderr)
	}
}

func TestFurNSGoSceneObject(t *testing.T) {
	dir := t.TempDir()
	furBall(t, filepath.Join(dir, "ball.glb"))
	in := filepath.Join(dir, "pets.scene.yaml")
	src := "version: 4\nname: Pets\nlayers:\n  - name: main\n    objects:\n      - id: cat\n        \"y\": 0.5\n        scaleX: 2\n        scaleY: 2\n        scaleZ: 2\n        model: ball.glb\n"
	if err := os.WriteFile(in, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	code, doc, stderr := runFur(t, in, "-object", "cat", "-format", "nsgo", "-shells", "8", "-tex-size", "64", "-density", "1")
	if code != ExitOK || !doc.OK {
		t.Fatalf("exit %d %+v\n%s", code, doc, stderr)
	}
	out := filepath.Join(dir, "pets-fur.scene.yaml")
	if doc.Output != out || doc.ShellModel != filepath.Join(dir, "pets-fur.cat.shells.glb") {
		t.Fatalf("wrote %s and %s", doc.Output, doc.ShellModel)
	}
	// The scale makes the world area four times the model's.
	if doc.FurCount < 4*doc.Strands-100 || doc.FurCount > 4*doc.Strands+100 {
		t.Fatalf("%d strands for %d in the object's space", doc.FurCount, doc.Strands)
	}
	raw, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	sdoc, err := sceneformat.ParseWith(raw, sceneformat.ParseOptions{File: out})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "cat_fur_shells") {
		t.Fatalf("no shells child in\n%s", raw)
	}
	built, err := scenemodel.Build(sdoc, scene3d.NewNode("root"), scenemodel.NewAssets(os.DirFS(dir)))
	if err != nil {
		t.Fatal(err)
	}
	if len(built.Furs) != 1 || built.Furs[0].Object != "cat" {
		t.Fatalf("built %d furs", len(built.Furs))
	}
	// The child's shells sit on the scaled ball: its world bounds are 2 m across plus the fur.
	for _, d := range built.Drawables {
		if d.Object != "cat_fur_shells" {
			continue
		}
		w := d.Node.WorldMatrix()
		lo, hi := math3d.Vec3{X: 1e9}, math3d.Vec3{X: -1e9}
		for _, p := range d.Parts[0].Mesh.Positions {
			q := w.TransformPoint(p)
			lo.X, hi.X = min(lo.X, q.X), max(hi.X, q.X)
		}
		if hi.X-lo.X < 1.95 || hi.X-lo.X > 2.05 {
			t.Fatalf("the shells' base is %.3f m across, want the 2 m ball", hi.X-lo.X)
		}
		return
	}
	t.Fatal("no shells drawable")
}

// TestFurHairMask checks -hair-mask, which took over haircard's fur shells: every layer carries its height h, taper 1-h and root occlusion 0.25+0.75h in _HAIR_MASK, the shells reach haircard's 64-layer range, and without the flag the file is the same as before, with no such attribute.
func TestFurHairMask(t *testing.T) {
	dir := t.TempDir()
	ball := filepath.Join(dir, "ball.glb")
	furBall(t, ball)
	plain, masked := filepath.Join(dir, "plain.glb"), filepath.Join(dir, "masked.glb")
	for _, run := range []struct {
		out  string
		args []string
	}{{plain, nil}, {masked, []string{"-hair-mask"}}} {
		if code, doc, stderr := runFur(t, append([]string{ball, "-format", "layers", "-o", run.out, "-shells", "4", "-tex-size", "64"}, run.args...)...); code != ExitOK || !doc.OK {
			t.Fatalf("fur %v: exit %d %+v\n%s", run.args, code, doc, stderr)
		}
	}
	for _, c := range []struct {
		path string
		mask bool
	}{{plain, false}, {masked, true}} {
		data, err := os.ReadFile(c.path)
		if err != nil {
			t.Fatal(err)
		}
		ed, err := scenecore8.NewGLBEditor(data)
		if err != nil {
			t.Fatal(err)
		}
		layer := 0
		for _, mesh := range ed.Meshes {
			var prims []struct {
				Attributes map[string]int `json:"attributes"`
			}
			if err := json.Unmarshal(mesh["primitives"], &prims); err != nil {
				t.Fatal(err)
			}
			for _, prim := range prims {
				acc, ok := prim.Attributes[scenescatter.HairMaskAttribute]
				if ok != c.mask {
					t.Fatalf("%s: layer %d has %s %t, want %t", filepath.Base(c.path), layer, scenescatter.HairMaskAttribute, ok, c.mask)
				}
				if ok {
					off, stride, count, comp, err := ed.AccessorLayout(acc)
					if err != nil || comp != 5126 || count == 0 {
						t.Fatalf("layer %d: %s accessor component %d, %d values: %v", layer, scenescatter.HairMaskAttribute, comp, count, err)
					}
					if stride == 0 {
						stride = 12
					}
					h := float32(layer) / 4
					want := [3]float32{h, 1 - h, 0.25 + 0.75*h}
					for vi := range count {
						for k, x := range want {
							if got := math.Float32frombits(binary.LittleEndian.Uint32(ed.Bin[off+vi*stride+4*k:])); got != x {
								t.Fatalf("layer %d vertex %d channel %d = %v, want %v", layer, vi, k, got, x)
							}
						}
					}
				}
				layer++
			}
		}
		if layer != 5 {
			t.Fatalf("%s has %d layers, want 5", filepath.Base(c.path), layer)
		}
	}
	for _, n := range []string{"1", "64"} {
		if code, doc, stderr := runFur(t, ball, "-format", "layers", "-o", filepath.Join(dir, "n.glb"), "-shells", n, "-tex-size", "64", "-hair-mask"); code != ExitOK || doc.Shells != len(doc.Coverage) {
			t.Fatalf("-shells %s: exit %d %+v\n%s", n, code, doc, stderr)
		}
	}
}

func TestFurUsage(t *testing.T) {
	dir := t.TempDir()
	ball := filepath.Join(dir, "ball.glb")
	furBall(t, ball)
	for _, args := range [][]string{
		{ball, "-format", "layers", "-shells", "0"},
		{ball, "-shells", "3"},
		{ball, "-shells", "65"},
		{ball, "-clump", "2"},
		{ball, "-hair-mask"},
		{ball, "-format", "layers", "-material", "skin"},
		{ball, "-material", "nobody"},
		{ball, "-bone", "tail*"},
		{ball, "-object", "x"},
		{ball, "-format", "fbx"},
		{ball, "-o", filepath.Join(dir, "x.obj")},
		{ball, "-format", "nsgo", "-o", filepath.Join(dir, "x.glb")},
		{ball, "-comb", "1,2"},
		{ball, "-root-color", "brown"},
		{ball, "-format", "layers", "-tex-size", "100"},
		{ball, "-length-map", "vertex.r"},
		{ball, "-format", "layers", "-density-map", "vertex.q"},
	} {
		if code, doc, _ := runFur(t, args...); code != ExitUsage || doc.OK {
			t.Errorf("fur %v: exit %d, want usage", args, code)
		}
	}
}

// TestFurCoat checks the default -format glb: the model comes back with one more primitive of one material, coloured by the surface it grew on, and parts named bare stay as they were.
func TestFurCoat(t *testing.T) {
	dir := t.TempDir()
	ball := filepath.Join(dir, "ball.glb")
	furBall(t, ball)
	out := filepath.Join(dir, "ball-fur.glb")
	code, doc, stderr := runFur(t, ball, "-o", out, "-length", "0.05", "-budget", "30000")
	if code != ExitOK || !doc.OK || len(doc.Coats) != 1 || doc.Triangles > 33000 || doc.Shells < 14 {
		t.Fatalf("exit %d %+v\n%s", code, doc, stderr)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if g := furGLTF(t, data); len(g.Materials) != 2 || len(g.Images) != 2 || g.Materials[1].AlphaMode != "MASK" {
		t.Fatalf("%d materials, %d images: %+v", len(g.Materials), len(g.Images), g.Materials)
	}
	again := filepath.Join(dir, "again.glb")
	if code, doc, _ := runFur(t, out, "-o", again); code != ExitUsage || doc.OK {
		t.Errorf("a second coat over the first: exit %d", code)
	}
	if code, doc, _ := runFur(t, ball, "-o", again, "-bare", "sk*"); code != ExitUsage || doc.OK {
		t.Errorf("fur on nothing: exit %d", code)
	}
}
