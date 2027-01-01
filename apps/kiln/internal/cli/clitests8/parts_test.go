package clitests8

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clipose"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliuv"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func writePartsFixtureGLB(t *testing.T, dir, filename string) string {
	t.Helper()
	layer := scene3d.NewNode("main")

	mkTri := func(ox, oy, oz float32) render3d.Mesh {
		return render3d.Mesh{
			Positions: []math3d.Vec3{
				{X: ox, Y: oy, Z: oz},
				{X: ox + 1, Y: oy, Z: oz},
				{X: ox, Y: oy + 1, Z: oz},
			},
			Normals: []math3d.Vec3{{Z: 1}, {Z: 1}, {Z: 1}},
			UVs:     []math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 0, Y: 1}},
			Indices: []uint32{0, 1, 2},
		}
	}
	mkTwoIslands := func() render3d.Mesh {
		return render3d.Mesh{
			Positions: []math3d.Vec3{
				// Island 1
				{X: 0, Y: 0, Z: 0}, {X: 1, Y: 0, Z: 0}, {X: 0, Y: 1, Z: 0},
				// Island 2 (disconnected at X=5..6, Y=2..3)
				{X: 5, Y: 2, Z: 0}, {X: 6, Y: 2, Z: 0}, {X: 5, Y: 3, Z: 0},
			},
			Normals: []math3d.Vec3{{Z: 1}, {Z: 1}, {Z: 1}, {Z: 1}, {Z: 1}, {Z: 1}},
			UVs:     []math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 0, Y: 1}, {X: 0, Y: 0}, {X: 1, Y: 0}, {X: 0, Y: 1}},
			Indices: []uint32{0, 1, 2, 3, 4, 5},
		}
	}

	nHead := scene3d.NewNode("Head")
	nHead.SetPosition(math3d.Vec3{X: 0, Y: 2, Z: 0})
	_ = layer.AddChild(nHead)

	nProps := scene3d.NewNode("Loose_Props")
	_ = layer.AddChild(nProps)

	nHelper := scene3d.NewNode("Box_Collider")
	nHelper.SetPosition(math3d.Vec3{X: -3, Y: 0, Z: 0})
	_ = layer.AddChild(nHelper)

	matSteel := scenemodel.Material{
		Name:      "Steel",
		BaseColor: math3d.Vec4{X: 0.6, Y: 0.6, Z: 0.65, W: 1},
		Roughness: 0.3,
		Metallic:  0.9,
	}
	matWood := scenemodel.Material{
		Name:      "Wood",
		BaseColor: math3d.Vec4{X: 0.5, Y: 0.3, Z: 0.15, W: 1},
		Roughness: 0.8,
		Metallic:  0.0,
	}

	b := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": layer},
		Objects: map[string]*scene3d.Node{"Head": nHead, "Loose_Props": nProps, "Box_Collider": nHelper},
		Drawables: []*scenemodel.Drawable{
			{Node: nHead, Object: "Head", Parts: []scenemodel.Part{{Mesh: mkTri(0, 0, 0), MeshID: 1, Material: matSteel, MaterialID: 1}}},
			{Node: nProps, Object: "Loose_Props", Parts: []scenemodel.Part{{Mesh: mkTwoIslands(), MeshID: 2, Material: matWood, MaterialID: 2}}},
			{Node: nHelper, Object: "Box_Collider", Parts: []scenemodel.Part{{Mesh: mkTri(0, 0, 0), MeshID: 3, Material: matSteel, MaterialID: 1}}},
		},
		Meshes:    3,
		Materials: 2,
	}

	data, err := sceneexportglb.EncodeGLBFull(b, nil)
	if err != nil {
		t.Fatalf("EncodeGLBFull: %v", err)
	}
	glbPath := filepath.Join(dir, filename)
	if err := os.WriteFile(glbPath, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return glbPath
}

func TestPartsListCLI(t *testing.T) {
	dir := t.TempDir()
	glb := writePartsFixtureGLB(t, dir, "hero.glb")

	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{"parts", "list", glb, "-json"}, strings.NewReader(""), &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var doc cliuv.PartsListResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Operation != "list" || doc.PartCount != 3 || doc.TotalIslands != 4 {
		t.Fatalf("unexpected list result: %+v", doc)
	}

	stdout.Reset()
	stderr.Reset()
	code = cliassetgraph.Run([]string{"parts", "list", glb}, strings.NewReader(""), &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("human list exit %d: %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "Loose_Props") || !strings.Contains(stdout.String(), "islands: 4") {
		t.Errorf("unexpected human list output:\n%s", stdout.String())
	}
}

// TestMergeKeepPartsCLI runs kiln merge -keep-parts, which took over kiln parts merge.
// TestPartsTakesModelAlone checks that kiln parts lists the parts of a model it is given without a subcommand, and filters it when told what to keep.
func TestPartsTakesModelAlone(t *testing.T) {
	dir := t.TempDir()
	model := writePartsFixtureGLB(t, dir, "a.glb")
	run := func(args ...string) string {
		t.Helper()
		var stdout, stderr bytes.Buffer
		if code := cliassetgraph.Run(append([]string{"parts"}, args...), strings.NewReader(""), &stdout, &stderr); code != clicore.ExitOK {
			t.Fatalf("parts %v: exit %d: %s", args, code, stderr.String())
		}
		return stdout.String()
	}
	if a, b := run(model, "-json"), run("list", model, "-json"); a != b {
		t.Errorf("a model alone gives\n%s\nand with list\n%s", a, b)
	}
	out := filepath.Join(dir, "head.glb")
	run(model, "-keep", "Head", "-o", out)
	if said := run(out); !strings.Contains(said, "Head") || strings.Contains(said, "Loose_Props") {
		t.Errorf("after -keep Head:\n%s", said)
	}
}

func TestMergeKeepPartsCLI(t *testing.T) {
	dir := t.TempDir()
	a := writePartsFixtureGLB(t, dir, "part_a.glb")
	b := writePartsFixtureGLB(t, dir, "part_b.glb")
	mergedPath := filepath.Join(dir, "combined.glb")

	var stdout, stderr bytes.Buffer
	run := func(args ...string) clipose.MergeResult {
		t.Helper()
		stdout.Reset()
		stderr.Reset()
		if code := cliassetgraph.Run(append([]string{"merge", a, b, "-keep-parts", "-o", mergedPath, "-json"}, args...), strings.NewReader(""), &stdout, &stderr); code != clicore.ExitOK {
			t.Fatalf("merge %v: exit %d, stderr=%s stdout=%s", args, code, stderr.String(), stdout.String())
		}
		var doc clipose.MergeResult
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("unmarshal merge json: %v\n%s", err, stdout.String())
		}
		return doc
	}
	list := func() cliuv.PartsListResult {
		t.Helper()
		stdout.Reset()
		if code := cliassetgraph.Run([]string{"parts", "list", mergedPath, "-json"}, strings.NewReader(""), &stdout, &stderr); code != clicore.ExitOK {
			t.Fatalf("parts list: exit %d: %s", code, stderr.String())
		}
		var doc cliuv.PartsListResult
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatal(err)
		}
		return doc
	}

	doc := run()
	if doc.Inputs != 2 || doc.PrimitivesBefore != 6 || doc.PrimitivesAfter != 6 || doc.MaterialsAfter != 4 {
		t.Fatalf("unexpected merge result: %+v", doc)
	}
	var names []string
	for _, p := range list().Parts {
		names = append(names, p.Name+" "+p.Material)
	}
	if got, want := strings.Join(names, ", "), "Head Steel, Loose_Props Wood, Box_Collider Steel, Head Steel.001, Loose_Props Wood.001, Box_Collider Steel.001"; got != want {
		t.Errorf("parts %q, want %q", got, want)
	}

	if doc = run("-dedup-materials"); doc.PrimitivesAfter != 6 || doc.MaterialsAfter != 2 {
		t.Errorf("-dedup-materials: %+v, want 6 parts with 2 materials", doc)
	}

	// The layout moves each input as a whole; the two are 9 metres wide.
	if doc = run("-layout", "row", "-spacing", "1", "-center"); doc.Bounds == nil || doc.Bounds.Size[0] != 19 || doc.Bounds.Center[0] != 0 || doc.Placements[1].Offset[0]-doc.Placements[0].Offset[0] != 10 {
		t.Errorf("-layout row: %+v bounds %+v, want 19 metres around x=0", doc.Placements, doc.Bounds)
	}
	if wb := list().WorldBounds; wb == nil || wb.Min[0] != -9.5 || wb.Max[0] != 9.5 {
		t.Errorf("-layout row wrote the bounds %+v, want x -9.5 to 9.5", wb)
	}

	if doc = run("-merge-by-material"); doc.PrimitivesBefore != 6 || doc.PrimitivesAfter != 2 || doc.MaterialsAfter != 2 {
		t.Fatalf("-merge-by-material: %+v", doc)
	}
	if listDoc := list(); listDoc.PartCount != 2 || listDoc.TotalTriangles != 8 {
		t.Errorf("reloaded merged list = %+v, want 2 parts and 8 triangles", listDoc)
	}

	for _, args := range [][]string{
		{"merge", a, "-keep-parts", "-o", mergedPath},
		{"merge", a, b, "-keep-parts", "-dedup-verts", "-o", mergedPath},
		{"merge", a, b, "-keep-parts", "-recalc-normals", "-o", mergedPath},
	} {
		if code := cliassetgraph.Run(args, strings.NewReader(""), &stdout, &stderr); code != clicore.ExitUsage {
			t.Errorf("%v: exit %d, want %d", args, code, clicore.ExitUsage)
		}
	}
	stderr.Reset()
	if code := cliassetgraph.Run([]string{"parts", "merge", a, b}, strings.NewReader(""), &stdout, &stderr); code != clicore.ExitUsage || !strings.Contains(stderr.String(), "kiln merge") || !strings.Contains(stderr.String(), "-keep-parts") {
		t.Errorf("parts merge: exit %d, %s", code, stderr.String())
	}
}

// TestPartsFilterByMaterialAndIndex covers what kiln parts filter took over from kiln meshsubmesh.
func TestPartsFilterByMaterialAndIndex(t *testing.T) {
	dir := t.TempDir()
	in := writePartsFixtureGLB(t, dir, "hero.glb")
	run := func(out string, args ...string) (cliuv.PartsFilterResult, int) {
		t.Helper()
		var stdout, stderr bytes.Buffer
		code := cliassetgraph.Run(append([]string{"parts", "filter", in, "-o", filepath.Join(dir, out), "-json"}, args...), strings.NewReader(""), &stdout, &stderr)
		var doc cliuv.PartsFilterResult
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("%v: %v\n%s%s", args, err, stdout.String(), stderr.String())
		}
		return doc, code
	}
	for _, c := range []struct{ args, kept string }{
		{"-keep Wood", "Loose_Props"},
		{"-drop St*", "Loose_Props"},
		{"-keep 0,2", "Head Box_Collider"},
		{"-min-tris 2", "Loose_Props"},
		{"-one-mesh", "Head Loose_Props Box_Collider"},
	} {
		doc, code := run("out.glb", strings.Fields(c.args)...)
		if code != clicore.ExitOK || strings.Join(doc.Kept, " ") != c.kept || len(doc.Diagnostics) != 0 {
			t.Errorf("parts filter %s: exit %d, kept %v, %v, want %s", c.args, code, doc.Kept, doc.Diagnostics, c.kept)
		}
	}

	doc, code := run("out.glb", "-drop", "*_Collider,Glass")
	if code != clicore.ExitOK || len(doc.Unmatched) != 1 || doc.Unmatched[0] != "Glass" || len(doc.Diagnostics) != 1 || doc.Diagnostics[0].Code != diag.CodePartsUnmatched {
		t.Errorf("an unmatched pattern: exit %d, %+v", code, doc)
	}
	if doc, code := run("out.obj", "-keep", "Head"); code != clicore.ExitOK || doc.Bytes == 0 || len(doc.Sidecars) != 1 {
		t.Errorf("-o out.obj: exit %d, %+v", code, doc)
	}

	if _, code := run("one.glb", "-one-mesh", "-sort", "tris-desc", "-drop", "2"); code != clicore.ExitOK {
		t.Fatalf("-one-mesh: exit %d", code)
	}
	data, err := os.ReadFile(filepath.Join(dir, "one.glb"))
	if err != nil {
		t.Fatal(err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatal(err)
	}
	var mats []string
	for _, p := range g.Meshes[0].Primitives {
		mats = append(mats, g.Materials[p.Material].Name)
	}
	if len(g.Meshes) != 1 || strings.Join(mats, " ") != "Wood Steel" {
		t.Errorf("-one-mesh -sort tris-desc wrote %d meshes, the first with %v, want one with Wood and Steel", len(g.Meshes), mats)
	}

	for _, args := range []string{"-keep Head -sort draw-order", "-one-mesh -sort size", "-min-tris -1", "-keep Head -o x.png"} {
		if _, code := run("out.glb", strings.Fields(args)...); code != clicore.ExitUsage {
			t.Errorf("parts filter %s: exit %d, want %d", args, code, clicore.ExitUsage)
		}
	}
}

func TestPartsFilterCLI(t *testing.T) {
	dir := t.TempDir()
	glb := writePartsFixtureGLB(t, dir, "hero.glb")
	outPath := filepath.Join(dir, "clean.glb")

	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{"parts", "filter", glb, "-drop", "*_Collider", "-o", outPath, "-json"}, strings.NewReader(""), &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("filter exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var doc cliuv.PartsFilterResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal filter json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.PartsBefore != 3 || doc.PartsAfter != 2 || len(doc.Dropped) != 1 {
		t.Fatalf("unexpected filter result: %+v", doc)
	}
	if _, err := os.Stat(outPath); err != nil {
		t.Fatalf("missing filtered file: %v", err)
	}
}

func TestPartsUsageErrors(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run([]string{"parts"}, strings.NewReader(""), &stdout, &stderr); code != clicore.ExitUsage {
		t.Errorf("missing subcommand exit = %d, want %d", code, clicore.ExitUsage)
	}
	stdout.Reset()
	stderr.Reset()
	if code := cliassetgraph.Run([]string{"parts", "list", "a.glb", "-by", "island", "-json"}, strings.NewReader(""), &stdout, &stderr); code != clicore.ExitUsage {
		t.Errorf("disallowed flag exit = %d, want %d", code, clicore.ExitUsage)
	}
	var errDoc clicore.JSONResult
	if err := json.Unmarshal(stdout.Bytes(), &errDoc); err != nil || errDoc.OK {
		t.Errorf("expected failure JSON envelope, got %q (err=%v)", stdout.String(), err)
	}
}
