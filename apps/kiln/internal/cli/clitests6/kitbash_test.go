package clitests6

import (
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climatops"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func writeKitbashBoxGLB(t *testing.T, outPath, name, matName string, minPt, maxPt math3d.Vec3, socketName string, socketPos math3d.Vec3) {
	t.Helper()
	root := scene3d.NewNode("main")
	obj := scene3d.NewNode(name)
	_ = root.AddChild(obj)
	if socketName != "" {
		sock := scene3d.NewNode(socketName)
		sock.SetPosition(socketPos)
		_ = obj.AddChild(sock)
	}

	x0, y0, z0 := minPt.X, minPt.Y, minPt.Z
	x1, y1, z1 := maxPt.X, maxPt.Y, maxPt.Z
	positions := []math3d.Vec3{
		{X: x0, Y: y0, Z: z1}, {X: x1, Y: y0, Z: z1}, {X: x1, Y: y1, Z: z1}, {X: x0, Y: y1, Z: z1},
		{X: x1, Y: y0, Z: z0}, {X: x0, Y: y0, Z: z0}, {X: x0, Y: y1, Z: z0}, {X: x1, Y: y1, Z: z0},
		{X: x1, Y: y0, Z: z1}, {X: x1, Y: y0, Z: z0}, {X: x1, Y: y1, Z: z0}, {X: x1, Y: y1, Z: z1},
		{X: x0, Y: y0, Z: z0}, {X: x0, Y: y0, Z: z1}, {X: x0, Y: y1, Z: z1}, {X: x0, Y: y1, Z: z0},
		{X: x0, Y: y1, Z: z1}, {X: x1, Y: y1, Z: z1}, {X: x1, Y: y1, Z: z0}, {X: x0, Y: y1, Z: z0},
		{X: x0, Y: y0, Z: z0}, {X: x1, Y: y0, Z: z0}, {X: x1, Y: y0, Z: z1}, {X: x0, Y: y0, Z: z1},
	}
	normals := []math3d.Vec3{
		{Z: 1}, {Z: 1}, {Z: 1}, {Z: 1},
		{Z: -1}, {Z: -1}, {Z: -1}, {Z: -1},
		{X: 1}, {X: 1}, {X: 1}, {X: 1},
		{X: -1}, {X: -1}, {X: -1}, {X: -1},
		{Y: 1}, {Y: 1}, {Y: 1}, {Y: 1},
		{Y: -1}, {Y: -1}, {Y: -1}, {Y: -1},
	}
	var indices []uint32
	for f := range uint32(6) {
		base := f * 4
		indices = append(indices, base, base+1, base+2, base, base+2, base+3)
	}
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{name: obj},
		Drawables: []*scenemodel.Drawable{{
			Node:   obj,
			Object: name,
			Parts: []scenemodel.Part{{
				MeshID:     1,
				MaterialID: 1,
				Mesh: render3d.Mesh{
					Positions: positions,
					Normals:   normals,
					Indices:   indices,
				},
				Material: scenemodel.Material{
					Name:      matName,
					BaseColor: math3d.Vec4{X: 0.4, Y: 0.4, Z: 0.4, W: 1},
					Roughness: 0.5,
					Metallic:  0.2,
				},
			}},
		}},
		Meshes:    1,
		Materials: 1,
	}
	glb, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		t.Fatalf("ExportGLB(%s): %v", outPath, err)
	}
	if socketName != "" {
		glb = injectGLBSocketNode(t, glb, socketName, socketPos)
	}
	if err := os.WriteFile(outPath, glb, 0o644); err != nil {
		t.Fatalf("WriteFile(%s): %v", outPath, err)
	}
}

// injectGLBSocketNode adds an empty glTF socket node under node 0 in a GLB, matching Blender empty-socket exports.
func injectGLBSocketNode(t *testing.T, glb []byte, socketName string, pos math3d.Vec3) []byte {
	t.Helper()
	jLen := binary.LittleEndian.Uint32(glb[12:16])
	jsonRaw := glb[20 : 20+jLen]
	rest := glb[20+jLen:]

	var doc map[string]any
	if err := json.Unmarshal(jsonRaw, &doc); err != nil {
		t.Fatalf("unmarshal glb json: %v", err)
	}
	nodes, _ := doc["nodes"].([]any)
	sockIdx := len(nodes)
	nodes = append(nodes, map[string]any{
		"name":        socketName,
		"translation": []float64{float64(pos.X), float64(pos.Y), float64(pos.Z)},
	})
	if len(nodes) > 1 {
		if parent, ok := nodes[0].(map[string]any); ok {
			children, _ := parent["children"].([]any)
			parent["children"] = append(children, sockIdx)
		}
	}
	doc["nodes"] = nodes

	newJSON, err := json.Marshal(doc)
	if err != nil {
		t.Fatalf("marshal glb json: %v", err)
	}
	for len(newJSON)%4 != 0 {
		newJSON = append(newJSON, ' ')
	}
	total := 12 + 8 + len(newJSON) + len(rest)
	out := make([]byte, 0, total)
	var hdr [20]byte
	copy(hdr[0:12], glb[0:12])
	binary.LittleEndian.PutUint32(hdr[8:12], uint32(total))
	binary.LittleEndian.PutUint32(hdr[12:16], uint32(len(newJSON)))
	binary.LittleEndian.PutUint32(hdr[16:20], 0x4E4F534A)
	out = append(out, hdr[:]...)
	out = append(out, newJSON...)
	out = append(out, rest...)
	return out
}

func TestKitbashCLISingleAndBatch(t *testing.T) {
	dir := t.TempDir()
	writeKitbashBoxGLB(t, filepath.Join(dir, "hilt_a.glb"), "hilt_a", "HiltMat", math3d.Vec3{X: -0.1, Y: 0, Z: -0.1}, math3d.Vec3{X: 0.1, Y: 0.4, Z: 0.1}, "socket_guard", math3d.Vec3{Y: 0.4})
	writeKitbashBoxGLB(t, filepath.Join(dir, "hilt_b.glb"), "hilt_b", "HiltMat", math3d.Vec3{X: -0.12, Y: 0, Z: -0.12}, math3d.Vec3{X: 0.12, Y: 0.45, Z: 0.12}, "socket_guard", math3d.Vec3{Y: 0.45})
	writeKitbashBoxGLB(t, filepath.Join(dir, "blade_long.glb"), "blade_long", "BladeMat", math3d.Vec3{X: -0.05, Y: 0, Z: -0.02}, math3d.Vec3{X: 0.05, Y: 1.0, Z: 0.02}, "", math3d.Vec3{})
	writeKitbashBoxGLB(t, filepath.Join(dir, "blade_curved.glb"), "blade_curved", "BladeMat", math3d.Vec3{X: -0.06, Y: 0, Z: -0.02}, math3d.Vec3{X: 0.06, Y: 0.8, Z: 0.02}, "", math3d.Vec3{})

	specPath := filepath.Join(dir, "sword.kitbash.yaml")
	specYAML := `
name: sword
slots:
  - name: handle
    options:
      - {file: hilt_a.glb, weight: 2}
      - {file: hilt_b.glb, weight: 1}
  - name: blade
    attachTo: handle
    attachFace: top
    offset: [0, 0, 0]
    options:
      - {file: blade_long.glb, weight: 1}
      - {file: blade_curved.glb, weight: 1}
palettes:
  - name: steel
    overrides: {"*": {color: "#b8c0cc", metallic: 0.9, roughness: 0.25}}
  - name: gold
    overrides: {"*": {color: "#d4af37", metallic: 0.95, roughness: 0.2}}
`
	if err := os.WriteFile(specPath, []byte(specYAML), 0o644); err != nil {
		t.Fatal(err)
	}

	// Single-variant mode.
	outGLB := filepath.Join(dir, "single.glb")
	code, stdout, stderr := clitest1.RunCapture(t, "kitbash", specPath, "-o", outGLB, "-seed", "42", "-json")
	if code != clicore.ExitOK {
		t.Fatalf("single exit=%d stderr=%s stdout=%s", code, stderr, stdout)
	}
	var singleDoc climatops.KitbashResult
	if err := json.Unmarshal([]byte(stdout), &singleDoc); err != nil {
		t.Fatalf("unmarshal single json: %v\n%s", err, stdout)
	}
	if !singleDoc.OK || singleDoc.Count != 1 || len(singleDoc.Variants) != 1 || singleDoc.File != outGLB {
		t.Fatalf("unexpected single result: %+v", singleDoc)
	}
	v0 := singleDoc.Variants[0]
	if v0.Triangles != 24 || v0.Bounds == nil || v0.Palette == "" || len(v0.Parts) != 2 {
		t.Fatalf("unexpected single variant report: %+v", v0)
	}
	// Reload exported GLB to confirm it is valid.
	loaded, ds, _, err := clibakemaps.LoadBakeInput(outGLB)
	if err != nil || loaded == nil || loaded.Built == nil || len(ds) > 0 {
		t.Fatalf("reload single GLB failed: err=%v ds=%v", err, ds)
	}

	// Batch mode with -merge-materials and 8 unique combinations.
	outDir := filepath.Join(dir, "variants")
	code, stdout, stderr = clitest1.RunCapture(t, "kitbash", specPath, "-count", "8", "-out-dir", outDir, "-seed", "99", "-merge-materials", "-json")
	if code != clicore.ExitOK {
		t.Fatalf("batch exit=%d stderr=%s stdout=%s", code, stderr, stdout)
	}
	var batchDoc climatops.KitbashResult
	if err := json.Unmarshal([]byte(stdout), &batchDoc); err != nil {
		t.Fatalf("unmarshal batch json: %v\n%s", err, stdout)
	}
	if !batchDoc.OK || batchDoc.Count != 8 || batchDoc.UniqueCombinations != 8 || len(batchDoc.Variants) != 8 {
		t.Fatalf("unexpected batch result: ok=%v count=%d unique=%d variants=%d",
			batchDoc.OK, batchDoc.Count, batchDoc.UniqueCombinations, len(batchDoc.Variants))
	}
	for i, v := range batchDoc.Variants {
		wantPath := filepath.Join(outDir, "variant_00"+string(rune('0'+i))+".glb")
		if v.File != wantPath {
			t.Fatalf("variant %d path = %q, want %q", i, v.File, wantPath)
		}
		if _, err := os.Stat(v.File); err != nil {
			t.Fatalf("missing variant file %s: %v", v.File, err)
		}
		if v.DrawCalls != 1 || v.Materials != 1 || v.Triangles != 24 {
			t.Fatalf("variant %d merge-materials failed: draws=%d mats=%d tris=%d", i, v.DrawCalls, v.Materials, v.Triangles)
		}
	}
}

func TestKitbashCLISocketAndUsageErrors(t *testing.T) {
	dir := t.TempDir()
	writeKitbashBoxGLB(t, filepath.Join(dir, "hilt.glb"), "hilt", "HiltMat", math3d.Vec3{X: -0.1, Y: 0, Z: -0.1}, math3d.Vec3{X: 0.1, Y: 0.4, Z: 0.1}, "socket_blade", math3d.Vec3{Y: 0.4})
	writeKitbashBoxGLB(t, filepath.Join(dir, "blade.glb"), "blade", "BladeMat", math3d.Vec3{X: -0.05, Y: 0, Z: -0.02}, math3d.Vec3{X: 0.05, Y: 1.0, Z: 0.02}, "", math3d.Vec3{})

	specPath := filepath.Join(dir, "socket.kitbash.yaml")
	specYAML := `
slots:
  - name: handle
    options: [{file: hilt.glb}]
  - name: blade
    attachTo: handle
    attachFace: socket:socket_blade
    options: [{file: blade.glb}]
`
	if err := os.WriteFile(specPath, []byte(specYAML), 0o644); err != nil {
		t.Fatal(err)
	}

	outGLB := filepath.Join(dir, "socket_out.glb")
	code, stdout, stderr := clitest1.RunCapture(t, "kitbash", specPath, "-o", outGLB, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("socket exit=%d stderr=%s stdout=%s", code, stderr, stdout)
	}
	var doc climatops.KitbashResult
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Variants[0].Bounds == nil || math.Abs(doc.Variants[0].Bounds.Max[1]-1.4) > 1e-4 {
		t.Fatalf("unexpected socket bounds: %+v", doc.Variants[0].Bounds)
	}

	// Usage error: -o with -count 2
	code, _, _ = clitest1.RunCapture(t, "kitbash", specPath, "-o", outGLB, "-count", "2")
	if code != clicore.ExitUsage {
		t.Fatalf("expected ExitUsage for -o with -count 2, got %d", code)
	}
	// Usage error: -count 0
	code, _, _ = clitest1.RunCapture(t, "kitbash", specPath, "-count", "0")
	if code != clicore.ExitUsage {
		t.Fatalf("expected ExitUsage for -count 0, got %d", code)
	}
}
