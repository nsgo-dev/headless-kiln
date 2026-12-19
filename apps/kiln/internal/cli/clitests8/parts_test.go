package clitests8

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliuv"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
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

func TestPartsSplitCLI(t *testing.T) {
	dir := t.TempDir()
	glb := writePartsFixtureGLB(t, dir, "hero.glb")

	// Split by island with bottom pivot
	outDir := filepath.Join(dir, "islands")
	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{"parts", "split", glb, "-by", "island", "-out-dir", outDir, "-center-pivot", "bottom", "-json"}, strings.NewReader(""), &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("split island exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var doc cliuv.PartsSplitResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal split json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.PieceCount != 4 || doc.By != "island" || doc.CenterPivot != "bottom" {
		t.Fatalf("unexpected split result: %+v", doc)
	}
	for _, p := range doc.Pieces {
		if _, err := os.Stat(p.File); err != nil {
			t.Errorf("missing split file %s: %v", p.File, err)
		}
		if p.Bounds == nil || math.Abs(p.Bounds.Min[1]) > 1e-4 {
			t.Errorf("piece %s expected bottom-centered Min.Y=0, got %+v", p.Name, p.Bounds)
		}
	}

	// Split by material
	matDir := filepath.Join(dir, "by_mat")
	stdout.Reset()
	stderr.Reset()
	code = cliassetgraph.Run([]string{"parts", "split", glb, "-by", "material", "-out-dir", matDir, "-json"}, strings.NewReader(""), &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("split material exit %d: %s", code, stderr.String())
	}
	var matDoc cliuv.PartsSplitResult
	if err := json.Unmarshal(stdout.Bytes(), &matDoc); err != nil {
		t.Fatalf("unmarshal mat split json: %v", err)
	}
	if !matDoc.OK || matDoc.PieceCount != 2 {
		t.Fatalf("unexpected material split result: %+v", matDoc)
	}
}

func TestPartsMergeCLI(t *testing.T) {
	dir := t.TempDir()
	a := writePartsFixtureGLB(t, dir, "part_a.glb")
	b := writePartsFixtureGLB(t, dir, "part_b.glb")
	mergedPath := filepath.Join(dir, "combined.glb")

	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{"parts", "merge", a, b, "-o", mergedPath, "-join-same-material", "-json"}, strings.NewReader(""), &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("merge exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var doc cliuv.PartsMergeResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal merge json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Inputs != 2 || doc.PartsBefore != 6 || doc.PartsAfter != 2 || doc.MaterialsAfter != 2 {
		t.Fatalf("unexpected merge result: %+v", doc)
	}
	if _, err := os.Stat(mergedPath); err != nil {
		t.Fatalf("missing merged file: %v", err)
	}

	// Reload merged GLB via parts list to verify round-trip validity.
	stdout.Reset()
	stderr.Reset()
	code = cliassetgraph.Run([]string{"parts", "list", mergedPath, "-json"}, strings.NewReader(""), &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("reload merged glb exit %d: %s", code, stderr.String())
	}
	var listDoc cliuv.PartsListResult
	if err := json.Unmarshal(stdout.Bytes(), &listDoc); err != nil {
		t.Fatalf("unmarshal reload list json: %v", err)
	}
	if !listDoc.OK || listDoc.PartCount != 2 || listDoc.TotalTriangles != 8 {
		t.Errorf("reloaded merged list = %+v, want 2 parts and 8 triangles", listDoc)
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
