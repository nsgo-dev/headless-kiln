package clitests6

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climatops"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func writeMatOpsFixtureGLB(t *testing.T, dir string) string {
	t.Helper()
	root := scene3d.NewNode("root")
	layer := scene3d.NewNode("main")
	_ = root.AddChild(layer)

	mkMesh := func() render3d.Mesh {
		return render3d.Mesh{
			Positions: []math3d.Vec3{{X: 0, Y: 0, Z: 0}, {X: 1, Y: 0, Z: 0}, {X: 0, Y: 1, Z: 0}},
			Normals:   []math3d.Vec3{{Z: 1}, {Z: 1}, {Z: 1}},
			UVs:       []math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 0, Y: 1}},
			Indices:   []uint32{0, 1, 2},
		}
	}

	n1 := scene3d.NewNode("Body")
	_ = layer.AddChild(n1)
	n2 := scene3d.NewNode("Shield_Left")
	n2.SetPosition(math3d.Vec3{X: 2, Y: 0, Z: 0})
	_ = layer.AddChild(n2)
	n3 := scene3d.NewNode("Shield_Right")
	n3.SetPosition(math3d.Vec3{X: -2, Y: 0, Z: 0})
	_ = layer.AddChild(n3)

	matBody := scenemodel.Material{
		Name:      "Cloth",
		BaseColor: math3d.Vec4{X: 0.1, Y: 0.2, Z: 0.7, W: 1},
		Roughness: 0.85,
		Metallic:  0.0,
	}
	matSteelA := scenemodel.Material{
		Name:      "Steel_A",
		BaseColor: math3d.Vec4{X: 0.6, Y: 0.6, Z: 0.6, W: 1},
		Roughness: 0.3,
		Metallic:  0.95,
	}
	matSteelB := scenemodel.Material{
		Name:      "Steel_B",
		BaseColor: math3d.Vec4{X: 0.602, Y: 0.6, Z: 0.598, W: 1},
		Roughness: 0.304,
		Metallic:  0.95,
	}

	b := &scenemodel.Built{
		Drawables: []*scenemodel.Drawable{
			{Node: n1, Object: "Body", Parts: []scenemodel.Part{{Mesh: mkMesh(), MeshID: 1, Material: matBody, MaterialID: 1}}},
			{Node: n2, Object: "Shield_Left", Parts: []scenemodel.Part{{Mesh: mkMesh(), MeshID: 2, Material: matSteelA, MaterialID: 2}}},
			{Node: n3, Object: "Shield_Right", Parts: []scenemodel.Part{{Mesh: mkMesh(), MeshID: 3, Material: matSteelB, MaterialID: 3}}},
		},
		Meshes:    3,
		Materials: 3,
	}
	b.Layers = map[string]*scene3d.Node{"main": layer}
	b.Objects = map[string]*scene3d.Node{"Body": n1, "Shield_Left": n2, "Shield_Right": n3}

	data, err := sceneexportglb.EncodeGLBFull(b, nil)
	if err != nil {
		t.Fatalf("EncodeGLBFull: %v", err)
	}
	glbPath := filepath.Join(dir, "knight.glb")
	if err := os.WriteFile(glbPath, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return glbPath
}

func TestMatOpsListCLI(t *testing.T) {
	dir := t.TempDir()
	glb := writeMatOpsFixtureGLB(t, dir)

	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{"matops", "list", glb, "-json"}, strings.NewReader(""), &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var doc climatops.MatopsListResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Operation != "list" {
		t.Fatalf("unexpected result: %+v", doc)
	}
	if doc.MaterialCount != 3 || doc.DuplicateCount != 1 || doc.DrawCalls != 3 {
		t.Errorf("counts = mat:%d dup:%d draws:%d, want 3, 1, 3", doc.MaterialCount, doc.DuplicateCount, doc.DrawCalls)
	}
	if len(doc.Warnings) == 0 {
		t.Errorf("expected duplicate material audit warning")
	}

	// Human-readable output.
	stdout.Reset()
	stderr.Reset()
	code = cliassetgraph.Run([]string{"matops", "list", glb}, strings.NewReader(""), &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("human list exit %d: %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "Steel_A") || !strings.Contains(stdout.String(), "warning:") {
		t.Errorf("unexpected human output:\n%s", stdout.String())
	}
}

func TestMatOpsMergeCLI(t *testing.T) {
	dir := t.TempDir()
	glb := writeMatOpsFixtureGLB(t, dir)
	outGLB := filepath.Join(dir, "merged.glb")

	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{"matops", "merge", glb, "-o", outGLB, "-tolerance", "0.01", "-join-parts", "-json"}, strings.NewReader(""), &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var doc climatops.MatopsMergeResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.MaterialsBefore != 3 || doc.MaterialsAfter != 2 || doc.DrawCallsBefore != 3 || doc.DrawCallsAfter != 2 {
		t.Fatalf("unexpected merge result: %+v", doc)
	}

	// Verify listing the merged GLB shows 2 materials and 2 draw calls.
	stdout.Reset()
	stderr.Reset()
	code = cliassetgraph.Run([]string{"matops", "list", outGLB, "-json"}, strings.NewReader(""), &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("list merged exit %d: %s", code, stderr.String())
	}
	var listDoc climatops.MatopsListResult
	if err := json.Unmarshal(stdout.Bytes(), &listDoc); err != nil {
		t.Fatal(err)
	}
	if listDoc.MaterialCount != 2 || listDoc.DrawCalls != 2 || listDoc.DuplicateCount != 0 {
		t.Errorf("merged list = mat:%d draws:%d dup:%d, want 2, 2, 0", listDoc.MaterialCount, listDoc.DrawCalls, listDoc.DuplicateCount)
	}
}

func TestMatOpsEditCLI(t *testing.T) {
	dir := t.TempDir()
	glb := writeMatOpsFixtureGLB(t, dir)
	outGLB := filepath.Join(dir, "edited.glb")

	texPath := filepath.Join(dir, "orm.png")
	img := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	for y := range 4 {
		for x := range 4 {
			img.Set(x, y, color.NRGBA{R: 255, G: 128, B: 200, A: 255})
		}
	}
	f, err := os.Create(texPath)
	if err != nil {
		t.Fatal(err)
	}
	_ = png.Encode(f, img)
	_ = f.Close()

	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{
		"matops", "edit", glb,
		"-match", "Cloth",
		"-color", "#ff336680",
		"-roughness", "0.4",
		"-metallic", "0.2",
		"-emissive", "#00ff88",
		"-emissive-intensity", "2.5",
		"-double-sided", "true",
		"-alpha", "blend",
		"-rename", "Velvet",
		"-orm-tex", texPath,
		"-o", outGLB,
		"-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var doc climatops.MatopsEditResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	if !doc.OK || doc.ModifiedParts != 1 || len(doc.MatchedSlots) != 1 || doc.MatchedSlots[0] != "Cloth" {
		t.Fatalf("unexpected edit result: %+v", doc)
	}

	// Re-list edited GLB to verify persisted changes.
	stdout.Reset()
	stderr.Reset()
	code = cliassetgraph.Run([]string{"matops", "list", outGLB, "-json"}, strings.NewReader(""), &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("list edited exit %d: %s", code, stderr.String())
	}
	var listDoc climatops.MatopsListResult
	if err := json.Unmarshal(stdout.Bytes(), &listDoc); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, s := range listDoc.Slots {
		if s.Name == "Velvet" {
			found = true
			if s.AlphaMode != "blend" || !s.DoubleSided {
				t.Errorf("Velvet alpha=%s doubleSided=%v, want blend/true", s.AlphaMode, s.DoubleSided)
			}
			if len(s.Textures) == 0 {
				t.Errorf("expected ORM textures on Velvet, got none")
			}
		}
	}
	if !found {
		t.Errorf("Velvet slot not found in %+v", listDoc.Slots)
	}
}

func TestMatOpsAssignCLI(t *testing.T) {
	dir := t.TempDir()
	glb := writeMatOpsFixtureGLB(t, dir)
	outSlot := filepath.Join(dir, "assigned-slot.glb")

	// 1. Assign existing slot name to Shield_* parts.
	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{"matops", "assign", glb, "-part", "Shield_*", "-material", "Cloth", "-o", outSlot, "-json"}, strings.NewReader(""), &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("assign slot exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var doc climatops.MatopsAssignResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	if !doc.OK || doc.AssignedMaterial != "Cloth" || doc.ModifiedParts != 2 {
		t.Fatalf("unexpected assign slot result: %+v", doc)
	}

	// 2. Assign a *.material.yaml file to Body.
	matFile := filepath.Join(dir, "copper.material.yaml")
	if err := os.WriteFile(matFile, []byte("version: 1\ntype: material\nbaseColor: '#b87333'\nmetallic: 0.9\nroughness: 0.3\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	outFile := filepath.Join(dir, "assigned-file.glb")
	stdout.Reset()
	stderr.Reset()
	code = cliassetgraph.Run([]string{"matops", "assign", outSlot, "-part", "Body", "-material", matFile, "-o", outFile, "-json"}, strings.NewReader(""), &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("assign file exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var doc2 climatops.MatopsAssignResult
	if err := json.Unmarshal(stdout.Bytes(), &doc2); err != nil {
		t.Fatal(err)
	}
	if !doc2.OK || doc2.AssignedMaterial != "copper" || doc2.ModifiedParts != 1 {
		t.Fatalf("unexpected assign file result: %+v", doc2)
	}
}

func TestMatOpsUsageErrors(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run([]string{"matops"}, strings.NewReader(""), &stdout, &stderr); code != clicore.ExitUsage {
		t.Errorf("no subcommand exit = %d, want %d", code, clicore.ExitUsage)
	}
	stdout.Reset()
	stderr.Reset()
	if code := cliassetgraph.Run([]string{"matops", "list", "a.glb", "-roughness", "0.5"}, strings.NewReader(""), &stdout, &stderr); code != clicore.ExitUsage {
		t.Errorf("wrong flag for list exit = %d, want %d", code, clicore.ExitUsage)
	}
}
