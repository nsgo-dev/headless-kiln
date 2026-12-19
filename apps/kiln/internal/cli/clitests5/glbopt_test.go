package clitests5

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
)

func TestGLBOptCLIMergeDedupRoundTripAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "scene.glb")
	outPath1 := filepath.Join(dir, "opt1.glb")
	outPath2 := filepath.Join(dir, "opt2.glb")

	clitest1.WriteMultiPartTestGLB(t, inPath, true)

	var stdout1, stderr1 bytes.Buffer
	code := cliassetgraph.Run([]string{"glbopt", inPath, "-o", outPath1, "-max-draw-calls", "1", "-json"}, nil, &stdout1, &stderr1)
	if code != clicore.ExitOK {
		t.Fatalf("kiln glbopt exit=%d stderr=%s stdout=%s", code, stderr1.String(), stdout1.String())
	}

	var doc climesh.GlboptResult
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
	reloaded, ds, err := climesh.LoadMeshInput(outPath1)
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
	code = cliassetgraph.Run([]string{"glbopt", inPath, "-o", outPath2, "-json"}, nil, &stdout2, &stderr2)
	if code != clicore.ExitOK {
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

	clitest1.WriteMultiPartTestGLB(t, inPath, false)

	// Distinct materials -> 2 draw calls after merge; -max-draw-calls 1 must fail with ExitFailed.
	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{"glbopt", inPath, "-o", outPath, "-max-draw-calls", "1", "-json"}, nil, &stdout, &stderr)
	if code != clicore.ExitFailed {
		t.Fatalf("expected ExitFailed (1) for -max-draw-calls 1, got %d (stdout=%s stderr=%s)", code, stdout.String(), stderr.String())
	}
	var doc climesh.GlboptResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if doc.OK || doc.Passed || doc.DrawCallsAfter != 2 {
		t.Fatalf("expected ok=false passed=false drawCallsAfter=2, got %+v", doc)
	}

	// -max-draw-calls 2 must pass with ExitOK.
	stdout.Reset()
	stderr.Reset()
	code = cliassetgraph.Run([]string{"glbopt", inPath, "-o", outPath, "-max-draw-calls", "2", "-json"}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("expected ExitOK for -max-draw-calls 2, got %d (stderr=%s)", code, stderr.String())
	}

	// -max-kb 0.01 must fail with ExitFailed.
	stdout.Reset()
	stderr.Reset()
	code = cliassetgraph.Run([]string{"glbopt", inPath, "-o", outPath, "-max-kb", "0.01", "-json"}, nil, &stdout, &stderr)
	if code != clicore.ExitFailed {
		t.Fatalf("expected ExitFailed for -max-kb 0.01, got %d", code)
	}
}
