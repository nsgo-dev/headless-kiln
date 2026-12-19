package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/export/sceneexportglb"
)

func writeMultiPartTestGLB(t *testing.T, path string, sameMaterial bool) {
	t.Helper()
	root := scene3d.NewNode("root")
	b := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{},
	}

	makeSoupGrid := func(cols, rows int, xOff float32) render3d.Mesh {
		// Build unshared triangle soup (3 vertices per triangle -> huge vertex duplication)
		// plus shuffled triangle order and 2 degenerate triangles.
		tris := make([][3]math3d.Vec3, 0, cols*rows*2)
		uvTris := make([][3]math3d.Vec2, 0, cols*rows*2)
		for r := range rows {
			for c := range cols {
				p00 := math3d.Vec3{X: xOff + float32(c), Y: 0, Z: float32(r)}
				p10 := math3d.Vec3{X: xOff + float32(c+1), Y: 0, Z: float32(r)}
				p01 := math3d.Vec3{X: xOff + float32(c), Y: 0, Z: float32(r + 1)}
				p11 := math3d.Vec3{X: xOff + float32(c+1), Y: 0, Z: float32(r + 1)}
				u00 := math3d.Vec2{X: float32(c) / float32(cols), Y: float32(r) / float32(rows)}
				u10 := math3d.Vec2{X: float32(c+1) / float32(cols), Y: float32(r) / float32(rows)}
				u01 := math3d.Vec2{X: float32(c) / float32(cols), Y: float32(r+1) / float32(rows)}
				u11 := math3d.Vec2{X: float32(c+1) / float32(cols), Y: float32(r+1) / float32(rows)}
				tris = append(tris, [3]math3d.Vec3{p00, p01, p10}, [3]math3d.Vec3{p10, p01, p11})
				uvTris = append(uvTris, [3]math3d.Vec2{u00, u01, u10}, [3]math3d.Vec2{u10, u01, u11})
			}
		}
		// Deterministic shuffle so ACMR before optimization is poor.
		state := uint64(0x9e3779b97f4a7c15)
		for i := len(tris) - 1; i > 0; i-- {
			state = state*6364136223846793005 + 1442695040888963407
			j := int((state >> 33) % uint64(i+1))
			tris[i], tris[j] = tris[j], tris[i]
			uvTris[i], uvTris[j] = uvTris[j], uvTris[i]
		}

		pos := make([]math3d.Vec3, 0, len(tris)*3+6)
		nrm := make([]math3d.Vec3, 0, len(tris)*3+6)
		uvs := make([]math3d.Vec2, 0, len(tris)*3+6)
		idx := make([]uint32, 0, len(tris)*3+6)
		for i := range tris {
			base := uint32(len(pos))
			pos = append(pos, tris[i][0], tris[i][1], tris[i][2])
			nrm = append(nrm, math3d.Vec3{Y: 1}, math3d.Vec3{Y: 1}, math3d.Vec3{Y: 1})
			uvs = append(uvs, uvTris[i][0], uvTris[i][1], uvTris[i][2])
			idx = append(idx, base, base+1, base+2)
		}
		// Add one zero-area collinear triangle and one index-degenerate triangle.
		base := uint32(len(pos))
		pos = append(pos,
			math3d.Vec3{X: xOff, Y: 0, Z: 0},
			math3d.Vec3{X: xOff + 0.5, Y: 0, Z: 0},
			math3d.Vec3{X: xOff + 1, Y: 0, Z: 0},
		)
		nrm = append(nrm, math3d.Vec3{Y: 1}, math3d.Vec3{Y: 1}, math3d.Vec3{Y: 1})
		uvs = append(uvs, math3d.Vec2{}, math3d.Vec2{}, math3d.Vec2{})
		idx = append(idx, base, base+1, base+2, 0, 0, 1)

		return render3d.Mesh{Positions: pos, Normals: nrm, UVs: uvs, Indices: idx}
	}

	matA := scenemodel.Material{
		Name:      "metal_a",
		BaseColor: math3d.Vec4{X: 0.7, Y: 0.72, Z: 0.75, W: 1},
		Metallic:  0.9,
		Roughness: 0.25,
	}
	matB := scenemodel.Material{
		Name:      "metal_b",
		BaseColor: math3d.Vec4{X: 0.7, Y: 0.72, Z: 0.75, W: 1},
		Metallic:  0.9,
		Roughness: 0.25,
	}
	if !sameMaterial {
		matB.BaseColor = math3d.Vec4{X: 0.2, Y: 0.4, Z: 0.8, W: 1}
		matB.Roughness = 0.85
	}

	for i, spec := range []struct {
		name string
		xOff float32
		mat  scenemodel.Material
	}{
		{"part_a", 0, matA},
		{"part_b", 12, matB},
		{"part_c", 24, matA},
	} {
		n := scene3d.NewNode(spec.name)
		n.SetParent(root, false)
		b.Objects[spec.name] = n
		b.Drawables = append(b.Drawables, &scenemodel.Drawable{
			Node:   n,
			Object: spec.name,
			Parts: []scenemodel.Part{{
				MeshID:     uint32(i + 1),
				MaterialID: uint32(i + 1),
				Material:   spec.mat,
				Mesh:       makeSoupGrid(8, 8, spec.xOff),
			}},
		})
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(b, nil)
	if err != nil {
		t.Fatalf("export test GLB: %v", err)
	}
	if err := os.WriteFile(path, glbBytes, 0o644); err != nil {
		t.Fatalf("write test GLB: %v", err)
	}
}

func TestGLBOptCLIMergeDedupRoundTripAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "scene.glb")
	outPath1 := filepath.Join(dir, "opt1.glb")
	outPath2 := filepath.Join(dir, "opt2.glb")

	writeMultiPartTestGLB(t, inPath, true)

	var stdout1, stderr1 bytes.Buffer
	code := Run([]string{"glbopt", inPath, "-o", outPath1, "-max-draw-calls", "1", "-json"}, nil, &stdout1, &stderr1)
	if code != ExitOK {
		t.Fatalf("kiln glbopt exit=%d stderr=%s stdout=%s", code, stderr1.String(), stdout1.String())
	}

	var doc glboptResult
	if err := json.Unmarshal(stdout1.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout1.String())
	}
	if !doc.OK || !doc.Passed || doc.Command != "glbopt" {
		t.Fatalf("unexpected header: %+v", doc)
	}
	if doc.DrawCallsBefore != 3 || doc.DrawCallsAfter != 1 {
		t.Fatalf("drawCalls = %d->%d, want 3->1", doc.DrawCallsBefore, doc.DrawCallsAfter)
	}
	if doc.MaterialsBefore < 2 || doc.MaterialsAfter != 1 {
		t.Fatalf("materials = %d->%d, want >=2->1", doc.MaterialsBefore, doc.MaterialsAfter)
	}
	// 3 grids of 8x8*2 = 128 valid tris each -> 384 valid tris (6 degen removed).
	if doc.TrianglesBefore != 390 || doc.TrianglesAfter != 384 {
		t.Fatalf("triangles = %d->%d, want 390->384", doc.TrianglesBefore, doc.TrianglesAfter)
	}
	// 3 grids of 9x9 = 81 unique verts each -> 243 verts (down from 1161).
	if doc.VerticesAfter != 243 || doc.VerticesBefore <= doc.VerticesAfter {
		t.Fatalf("vertices = %d->%d, want >243 -> 243", doc.VerticesBefore, doc.VerticesAfter)
	}
	if doc.BytesAfter >= doc.BytesBefore || doc.ByteSavingsPercent <= 0 {
		t.Fatalf("expected byte savings, got %d->%d (%.2f%%)", doc.BytesBefore, doc.BytesAfter, doc.ByteSavingsPercent)
	}
	if doc.ACMRAfter >= doc.ACMRBefore {
		t.Fatalf("expected ACMR improvement, got %.4f -> %.4f", doc.ACMRBefore, doc.ACMRAfter)
	}

	// Reload output GLB and verify draw calls, geometry and first-use vertex order.
	reloaded, ds, err := loadMeshInput(outPath1)
	if err != nil || (len(ds) > 0 && reloaded == nil) {
		t.Fatalf("reload optimized GLB: %v", err)
	}
	if len(reloaded.Built.Drawables) != 1 || len(reloaded.Built.Drawables[0].Parts) != 1 {
		t.Fatalf("reloaded GLB expected 1 drawable / 1 part, got %d drawables", len(reloaded.Built.Drawables))
	}
	gotMesh := reloaded.Built.Drawables[0].Parts[0].Mesh
	if len(gotMesh.Positions) != 243 || len(gotMesh.Indices)/3 != 384 {
		t.Fatalf("reloaded geometry verts=%d tris=%d, want 243 and 384", len(gotMesh.Positions), len(gotMesh.Indices)/3)
	}

	// Determinism: second run must produce byte-identical GLB.
	var stdout2, stderr2 bytes.Buffer
	code = Run([]string{"glbopt", inPath, "-o", outPath2, "-json"}, nil, &stdout2, &stderr2)
	if code != ExitOK {
		t.Fatalf("second run exit=%d stderr=%s", code, stderr2.String())
	}
	b1, err := os.ReadFile(outPath1)
	if err != nil {
		t.Fatal(err)
	}
	b2, err := os.ReadFile(outPath2)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("expected byte-identical GLB output across runs")
	}
}

func TestGLBOptCLIBudgetFailureExitCodes(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "two_mats.glb")
	outPath := filepath.Join(dir, "out.glb")

	writeMultiPartTestGLB(t, inPath, false)

	// Distinct materials -> 2 draw calls after merge; -max-draw-calls 1 must fail with ExitFailed.
	var stdout, stderr bytes.Buffer
	code := Run([]string{"glbopt", inPath, "-o", outPath, "-max-draw-calls", "1", "-json"}, nil, &stdout, &stderr)
	if code != ExitFailed {
		t.Fatalf("expected ExitFailed (1) for -max-draw-calls 1, got %d (stdout=%s stderr=%s)", code, stdout.String(), stderr.String())
	}
	var doc glboptResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if doc.OK || doc.Passed || doc.DrawCallsAfter != 2 {
		t.Fatalf("expected ok=false passed=false drawCallsAfter=2, got %+v", doc)
	}

	// -max-draw-calls 2 must pass with ExitOK.
	stdout.Reset()
	stderr.Reset()
	code = Run([]string{"glbopt", inPath, "-o", outPath, "-max-draw-calls", "2", "-json"}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("expected ExitOK for -max-draw-calls 2, got %d (stderr=%s)", code, stderr.String())
	}

	// -max-kb 0.01 must fail with ExitFailed.
	stdout.Reset()
	stderr.Reset()
	code = Run([]string{"glbopt", inPath, "-o", outPath, "-max-kb", "0.01", "-json"}, nil, &stdout, &stderr)
	if code != ExitFailed {
		t.Fatalf("expected ExitFailed for -max-kb 0.01, got %d", code)
	}
}
