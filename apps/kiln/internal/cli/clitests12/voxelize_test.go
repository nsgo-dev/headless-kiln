package clitests12

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitexpack"
)

func TestCLIVoxelize_EndToEndAndJSON(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "corner.glb")
	outPath := filepath.Join(dir, "corner_voxel.glb")

	clitest2.WriteHitboxTestBoxesGLB(t, inPath, [][6]float32{
		{0, 0, 0, 2.0, 0.5, 2.0},
		{0, 0.5, 0, 0.5, 2.0, 2.0},
	})

	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{
		"voxelize", inPath,
		"-res", "12",
		"-solid",
		"-greedy",
		"-palette", "8",
		"-baked-ao",
		"-o", outPath,
		"-json",
	}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("kiln voxelize failed (code %d): stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var rep clitexpack.VoxelizeCommandResult
	if err := json.Unmarshal(stdout.Bytes(), &rep); err != nil {
		t.Fatalf("parse json stdout: %v\n%s", err, stdout.String())
	}
	if !rep.OK || rep.Command != "voxelize" || rep.Version != clicore.JsonVersion {
		t.Fatalf("unexpected envelope: %+v", rep.JSONResult)
	}
	if rep.VoxelCount <= 0 {
		t.Fatalf("expected positive voxelCount, got %d", rep.VoxelCount)
	}
	if rep.GridDims != [3]int{12, 12, 12} {
		t.Fatalf("expected gridDims [12 12 12], got %v", rep.GridDims)
	}
	if rep.PaletteSize < 1 || rep.PaletteSize > 8 {
		t.Fatalf("expected paletteSize in [1,8], got %d", rep.PaletteSize)
	}
	if !(rep.OutputTriangles < rep.NaiveTriangles) {
		t.Fatalf("expected outputTriangles (%d) < naiveTriangles (%d)", rep.OutputTriangles, rep.NaiveTriangles)
	}
	if !(rep.TriReductionPercent > 50.0) {
		t.Fatalf("expected >50%% reduction, got %.2f%%", rep.TriReductionPercent)
	}
	if rep.Bounds.Max[0] <= rep.Bounds.Min[0] {
		t.Fatalf("expected valid bounds, got %+v", rep.Bounds)
	}

	info, err := os.Stat(outPath)
	if err != nil || info.Size() == 0 {
		t.Fatalf("expected non-empty output GLB at %s (err=%v)", outPath, err)
	}
	sc, ds, err := climesh.LoadMeshInput(outPath)
	if err != nil || sc == nil || sc.Built == nil {
		t.Fatalf("reload output GLB: err=%v diags=%v", err, ds)
	}
	if len(sc.Built.Drawables) != 1 || len(sc.Built.Drawables[0].Parts) != 1 {
		t.Fatalf("expected 1 drawable with 1 part, got %d", len(sc.Built.Drawables))
	}
	p := sc.Built.Drawables[0].Parts[0]
	if len(p.VertexColors) != len(p.Mesh.Positions) {
		t.Fatalf("reloaded GLB missing COLOR_0: %d vs %d verts", len(p.VertexColors), len(p.Mesh.Positions))
	}
}

func TestCLIVoxelize_GreedyVsNonGreedyFlag(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "box.glb")
	clitest2.WriteHitboxTestBoxesGLB(t, inPath, [][6]float32{{0, 0, 0, 2, 2, 2}})

	runOne := func(greedy string, name string) clitexpack.VoxelizeCommandResult {
		t.Helper()
		var stdout, stderr bytes.Buffer
		out := filepath.Join(dir, name+".glb")
		code := cliassetgraph.Run([]string{"voxelize", inPath, "-res", "10", "-greedy=" + greedy, "-o", out, "-json"}, nil, &stdout, &stderr)
		if code != clicore.ExitOK {
			t.Fatalf("greedy=%s failed (code %d): %s", greedy, code, stderr.String())
		}
		var rep clitexpack.VoxelizeCommandResult
		if err := json.Unmarshal(stdout.Bytes(), &rep); err != nil {
			t.Fatalf("parse json: %v", err)
		}
		return rep
	}

	gRep := runOne("true", "greedy")
	nRep := runOne("false", "naive")
	if !(gRep.OutputTriangles < nRep.OutputTriangles) {
		t.Fatalf("expected greedy tris (%d) < non-greedy tris (%d)", gRep.OutputTriangles, nRep.OutputTriangles)
	}
}

func TestCLIVoxelize_TextOutputAndUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "box.glb")
	outPath := filepath.Join(dir, "box_vox.glb")
	clitest2.WriteHitboxTestBoxesGLB(t, inPath, [][6]float32{{0, 0, 0, 1, 1, 1}})

	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{"voxelize", inPath, "-res", "8", "-o", outPath}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("text mode failed (code %d): %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "voxelize ") || !strings.Contains(stdout.String(), "voxels") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}

	cases := [][]string{
		{"voxelize"},
		{"voxelize", inPath, "-res", "1"},
		{"voxelize", inPath, "-palette", "-1"},
		{"voxelize", inPath, "-o", filepath.Join(dir, "bad.obj")},
	}
	for _, args := range cases {
		stdout.Reset()
		stderr.Reset()
		if got := cliassetgraph.Run(args, nil, &stdout, &stderr); got != clicore.ExitUsage {
			t.Errorf("args %v: expected ExitUsage (%d), got %d (stderr=%s)", args, clicore.ExitUsage, got, stderr.String())
		}
	}
}
