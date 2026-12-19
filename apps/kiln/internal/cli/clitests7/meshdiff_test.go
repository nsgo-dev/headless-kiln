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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clipose"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
)

func TestMeshDiffCLI(t *testing.T) {
	dir := t.TempDir()
	refPath := filepath.Join(dir, "ref.glb")
	samePath := filepath.Join(dir, "same.glb")
	shiftedPath := filepath.Join(dir, "shifted.glb")
	heatmapPath := filepath.Join(dir, "heatmap.glb")

	clitest3.WriteTestGLB(t, refPath, "ref", clitest2.MakeMeshDiffBoxMesh([3]float32{0, 0, 0}, [3]float32{1, 1, 1}), nil)
	clitest3.WriteTestGLB(t, samePath, "same", clitest2.MakeMeshDiffBoxMesh([3]float32{0, 0, 0}, [3]float32{1, 1, 1}), nil)
	clitest3.WriteTestGLB(t, shiftedPath, "shifted", clitest2.MakeMeshDiffBoxMesh([3]float32{0.25, 0, 0}, [3]float32{1.25, 1, 1}), nil)

	// 1. Identical meshes -> 0 error, ExitOK.
	code, stSame, stderr := clitest1.RunCapture(t, "meshdiff", refPath, samePath, "-samples", "512", "-max-error", "0.001", "-json")
	if code != clicore.ExitOK {
		t.Fatalf("meshdiff identical: exit %d, stderr=%s", code, stderr)
	}
	var resSame clipose.MeshdiffResult
	clitest1.DecodeOne(t, stSame, &resSame)
	if !resSame.OK || resSame.Command != "meshdiff" || !resSame.Passed {
		t.Fatalf("unexpected identical result: %+v", resSame)
	}
	if resSame.HausdorffMax != 0 || resSame.MeanNormalDeg != 0 {
		t.Fatalf("expected 0 error and 0 deg on identical mesh, got hausdorff=%v normal=%v",
			resSame.HausdorffMax, resSame.MeanNormalDeg)
	}

	// 2. Shifted mesh with heatmap and passing threshold.
	code, stShift, stderr := clitest1.RunCapture(t, "meshdiff", refPath, shiftedPath, "-samples", "1024", "-max-error", "0.3", "-heatmap", heatmapPath, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("meshdiff shifted pass: exit %d, stderr=%s", code, stderr)
	}
	var resShift clipose.MeshdiffResult
	clitest1.DecodeOne(t, stShift, &resShift)
	if !resShift.OK || !resShift.Passed {
		t.Fatalf("expected shifted mesh to pass -max-error 0.3: %+v", resShift)
	}
	if math.Abs(resShift.HausdorffMax-0.25) > 1e-5 {
		t.Fatalf("shifted HausdorffMax = %v, want 0.25", resShift.HausdorffMax)
	}
	if resShift.HeatmapFile != heatmapPath || resShift.HeatmapBytes == 0 {
		t.Fatalf("expected heatmap output, got file=%q bytes=%d", resShift.HeatmapFile, resShift.HeatmapBytes)
	}

	// Verify heatmap GLB reloads cleanly with valid COLOR_0 colors on every vertex.
	reloaded, ds, err := climesh.LoadMeshInput(heatmapPath)
	if err != nil || (len(ds) > 0 && reloaded == nil) {
		t.Fatalf("reload heatmap glb: %v", err)
	}
	part := reloaded.Built.Drawables[0].Parts[0]
	if len(part.VertexColors) != len(part.Mesh.Positions) || len(part.VertexColors) == 0 {
		t.Fatalf("reloaded COLOR_0 len = %d, positions = %d", len(part.VertexColors), len(part.Mesh.Positions))
	}
	var hasZeroErrBlue, hasHighErrWarm bool
	for _, c := range part.VertexColors {
		if c.X < 0.05 && c.Y < 0.05 && c.Z > 0.95 {
			hasZeroErrBlue = true
		}
		if c.X > 0.5 && c.Z < 0.1 {
			hasHighErrWarm = true
		}
	}
	if !hasZeroErrBlue || !hasHighErrWarm {
		t.Fatalf("expected heatmap COLOR_0 to contain both blue (zero error) and warm/red (high error) vertices")
	}

	// 3. Exceeding -max-error exits ExitFailed (1) and still writes one JSON doc with ok=false.
	code, stFail, _ := clitest1.RunCapture(t, "meshdiff", refPath, shiftedPath, "-samples", "512", "-max-error", "0.1", "-json")
	if code != clicore.ExitFailed {
		t.Fatalf("meshdiff exceed max-error: exit %d, want ExitFailed", code)
	}
	var resFail clipose.MeshdiffResult
	clitest1.DecodeOne(t, stFail, &resFail)
	if resFail.OK || resFail.Passed || resFail.Error == "" {
		t.Fatalf("expected failed JSON envelope, got %+v", resFail)
	}

	// 4. Normalized threshold fail check (0.25 / sqrt(3) ~= 0.1443 > 0.10).
	code, _, _ = clitest1.RunCapture(t, "meshdiff", refPath, shiftedPath, "-samples", "512", "-max-error", "0.10", "-normalized")
	if code != clicore.ExitFailed {
		t.Fatalf("meshdiff normalized fail: exit %d, want ExitFailed", code)
	}

	// 5. Determinism of CLI JSON and heatmap bytes.
	hm1 := filepath.Join(dir, "hm1.glb")
	hm2 := filepath.Join(dir, "hm2.glb")
	var out1, err1, out2, err2 bytes.Buffer
	c1 := cliassetgraph.Run([]string{"meshdiff", refPath, shiftedPath, "-samples", "512", "-heatmap", hm1, "-json"}, nil, &out1, &err1)
	c2 := cliassetgraph.Run([]string{"meshdiff", refPath, shiftedPath, "-samples", "512", "-heatmap", hm2, "-json"}, nil, &out2, &err2)
	if c1 != clicore.ExitOK || c2 != clicore.ExitOK {
		t.Fatalf("determinism runs failed: c1=%d c2=%d", c1, c2)
	}
	var r1, r2 clipose.MeshdiffResult
	if err := json.Unmarshal(out1.Bytes(), &r1); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(out2.Bytes(), &r2); err != nil {
		t.Fatal(err)
	}
	if r1.MeshDiffReport != r2.MeshDiffReport {
		t.Fatalf("non-deterministic report:\n%#v\n%#v", r1.MeshDiffReport, r2.MeshDiffReport)
	}
	b1, err := os.ReadFile(hm1)
	if err != nil {
		t.Fatal(err)
	}
	b2, err := os.ReadFile(hm2)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("non-deterministic heatmap GLB bytes (%d vs %d)", len(b1), len(b2))
	}

	// 6. Usage validation.
	if code, _, _ := clitest1.RunCapture(t, "meshdiff", refPath); code != clicore.ExitUsage {
		t.Errorf("meshdiff 1 arg: exit %d, want ExitUsage", code)
	}
	if code, _, _ := clitest1.RunCapture(t, "meshdiff", refPath, samePath, "-samples", "0"); code != clicore.ExitUsage {
		t.Errorf("meshdiff -samples 0: exit %d, want ExitUsage", code)
	}
	if code, _, _ := clitest1.RunCapture(t, "meshdiff", refPath, samePath, "-max-error", "-1"); code != clicore.ExitUsage {
		t.Errorf("meshdiff -max-error -1: exit %d, want ExitUsage", code)
	}
	if code, _, _ := clitest1.RunCapture(t, "meshdiff", refPath, samePath, "-heatmap", filepath.Join(dir, "bad.obj")); code != clicore.ExitUsage {
		t.Errorf("meshdiff -heatmap bad.obj: exit %d, want ExitUsage", code)
	}
}
