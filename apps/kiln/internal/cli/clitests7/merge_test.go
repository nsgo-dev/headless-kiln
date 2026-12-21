package clitests7

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clipose"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

func TestMergeCLI(t *testing.T) {
	dir := t.TempDir()
	pathA := filepath.Join(dir, "a.glb")
	pathB := filepath.Join(dir, "b.glb")
	outOrigin := filepath.Join(dir, "combined.glb")
	outRow := filepath.Join(dir, "row.glb")

	sharedColor := math3d.Vec4{X: 0.5, Y: 0.6, Z: 0.7, W: 1}
	clitest2.WriteMergeTestCubeGLB(t, pathA, "cube_a", sharedColor)
	clitest2.WriteMergeTestCubeGLB(t, pathB, "cube_b", sharedColor)

	// 1. Default origin merge with -json.
	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{"merge", pathA, pathB, "-o", outOrigin, "-json"}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("merge -json exited %d: stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var doc clipose.MergeResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal merge JSON: %v\nraw=%s", err, stdout.String())
	}
	if !doc.OK {
		t.Fatalf("merge JSON ok=false: %+v", doc)
	}
	if doc.Inputs != 2 || doc.PrimitivesBefore != 2 || doc.PrimitivesAfter != 1 {
		t.Fatalf("unexpected primitive counts: %+v", doc.MeshMergeReport)
	}
	if doc.MaterialsBefore != 2 || doc.MaterialsAfter != 1 {
		t.Fatalf("unexpected material counts: %+v", doc.MeshMergeReport)
	}
	if doc.TrianglesTotal != 24 {
		t.Fatalf("TrianglesTotal = %d, want 24", doc.TrianglesTotal)
	}

	raw, err := os.ReadFile(outOrigin)
	if err != nil {
		t.Fatalf("read combined GLB: %v", err)
	}
	gd, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatalf("gltf.Load combined GLB: %v", err)
	}
	if len(gd.Materials) != 1 {
		t.Fatalf("loaded glTF materials = %d, want 1", len(gd.Materials))
	}

	// 2. Row layout with -spacing 1.0.
	stdout.Reset()
	stderr.Reset()
	code = cliassetgraph.Run([]string{"merge", pathA, pathB, "-layout", "row", "-spacing", "1.0", "-o", outRow, "-json"}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("merge -layout row exited %d: stderr=%s", code, stderr.String())
	}
	var rowDoc clipose.MergeResult
	if err := json.Unmarshal(stdout.Bytes(), &rowDoc); err != nil {
		t.Fatalf("unmarshal row JSON: %v", err)
	}
	if rowDoc.Layout != "row" {
		t.Fatalf("layout = %q, want row", rowDoc.Layout)
	}
	if rowDoc.Bounds == nil || math.Abs(rowDoc.Bounds.Size[0]-3.0) > 1e-4 {
		t.Fatalf("row bounds = %+v, want Size.X ≈ 3.0", rowDoc.Bounds)
	}

	// 3. Usage error without inputs; one input batches its own primitives.
	stdout.Reset()
	stderr.Reset()
	code = cliassetgraph.Run([]string{"merge", "-o", outOrigin}, nil, &stdout, &stderr)
	if code != clicore.ExitUsage {
		t.Fatalf("merge without inputs exited %d, want ExitUsage (%d)", code, clicore.ExitUsage)
	}
	stdout.Reset()
	stderr.Reset()
	if code = cliassetgraph.Run([]string{"merge", pathA, "-o", filepath.Join(dir, "one.glb")}, nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("merge with 1 input exited %d: stderr=%s", code, stderr.String())
	}

	// 3b. -dedup-verts welds the two coincident cubes' shared vertices; -recompute-normals keeps a unit normal on each.
	stdout.Reset()
	stderr.Reset()
	outWeld := filepath.Join(dir, "welded.glb")
	if code = cliassetgraph.Run([]string{"merge", pathA, pathB, "-dedup-verts", "-recompute-normals", "-o", outWeld, "-json"}, nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("merge -dedup-verts exited %d: stderr=%s", code, stderr.String())
	}
	var weldDoc clipose.MergeResult
	if err := json.Unmarshal(stdout.Bytes(), &weldDoc); err != nil {
		t.Fatalf("unmarshal -dedup-verts JSON: %v", err)
	}
	if weldDoc.VerticesTotal*2 != doc.VerticesTotal || weldDoc.TrianglesTotal != doc.TrianglesTotal {
		t.Fatalf("-dedup-verts: %d verts %d tris, want %d and %d", weldDoc.VerticesTotal, weldDoc.TrianglesTotal, doc.VerticesTotal/2, doc.TrianglesTotal)
	}

	// 4. Usage error when missing -o.
	stdout.Reset()
	stderr.Reset()
	code = cliassetgraph.Run([]string{"merge", pathA, pathB}, nil, &stdout, &stderr)
	if code != clicore.ExitUsage {
		t.Fatalf("merge without -o exited %d, want ExitUsage (%d)", code, clicore.ExitUsage)
	}

	// 5. Usage error on invalid -layout.
	stdout.Reset()
	stderr.Reset()
	code = cliassetgraph.Run([]string{"merge", pathA, pathB, "-layout", "bogus", "-o", outOrigin}, nil, &stdout, &stderr)
	if code != clicore.ExitUsage {
		t.Fatalf("merge with invalid -layout exited %d, want ExitUsage (%d)", code, clicore.ExitUsage)
	}
}
