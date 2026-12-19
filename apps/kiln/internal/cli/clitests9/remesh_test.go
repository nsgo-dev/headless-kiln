package clitests9

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitintmask"
)

func TestRemeshCLI(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "cube.glb")
	outPath := filepath.Join(dir, "cube-remeshed.glb")
	clitest2.WriteRemeshTestGLB(t, inPath, true)

	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{
		"remesh", inPath,
		"-o", outPath,
		"-resolution", "24",
		"-sharp",
		"-smooth", "1",
		"-target-tris", "300",
		"-project-details",
		"-unwrap-uv",
		"-json",
	}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("kiln remesh exited %d: stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var res clitintmask.RemeshResult
	if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
		t.Fatalf("decode json: %v\nraw: %s", err, stdout.String())
	}
	if !res.OK || res.Command != "remesh" {
		t.Fatalf("unexpected envelope: %+v", res.JSONResult)
	}
	if res.File != outPath || res.Format != "glb" || res.Bytes <= 0 {
		t.Fatalf("unexpected output metadata: file=%q format=%q bytes=%d", res.File, res.Format, res.Bytes)
	}
	if res.BeforeTriangles != 12 || res.BeforeVertices != 8 {
		t.Errorf("unexpected before counts: verts=%d tris=%d", res.BeforeVertices, res.BeforeTriangles)
	}
	if !res.Watertight {
		t.Errorf("expected watertight output, got boundary=%d nonManifold=%d", res.BoundaryEdges, res.NonManifoldEdges)
	}
	if res.VoxelSize <= 0 {
		t.Errorf("expected positive voxelSize, got %v", res.VoxelSize)
	}
	if res.FeatureVertices == 0 {
		t.Errorf("expected sharp feature vertices > 0")
	}
	if res.UVCharts <= 0 {
		t.Errorf("expected UVCharts > 0")
	}
	if len(res.ProjectedAttrs) != 2 {
		t.Errorf("expected 2 projected attrs (normals, colors), got %v", res.ProjectedAttrs)
	}
	if _, err := os.Stat(outPath); err != nil {
		t.Fatalf("output file missing: %v", err)
	}

	// Verify the written GLB reloads cleanly.
	reloaded, ds, err := climesh.LoadMeshInput(outPath)
	if err != nil || reloaded == nil || len(reloaded.Built.Drawables) == 0 {
		t.Fatalf("reload output glb failed: err=%v diags=%v", err, ds)
	}
}

func TestRemeshCLIVoxelSizeAndOBJ(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "cube.glb")
	outPath := filepath.Join(dir, "cube.obj")
	clitest2.WriteRemeshTestGLB(t, inPath, false)

	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{
		"remesh", inPath,
		"-o", outPath,
		"-voxel-size", "0.08",
		"-smooth", "0",
		"-json",
	}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("kiln remesh obj exited %d: stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var res clitintmask.RemeshResult
	if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
		t.Fatalf("decode json: %v", err)
	}
	if !res.OK || res.Format != "obj" || !res.Watertight {
		t.Fatalf("unexpected obj remesh result: %+v", res)
	}
	if _, err := os.Stat(outPath); err != nil {
		t.Fatalf("output obj missing: %v", err)
	}
}

func TestRemeshCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "cube.glb")
	clitest2.WriteRemeshTestGLB(t, inPath, false)

	cases := []struct {
		name string
		args []string
	}{
		{"no args", []string{"remesh"}},
		{"too many args", []string{"remesh", inPath, inPath}},
		{"both res and voxel-size", []string{"remesh", inPath, "-resolution", "32", "-voxel-size", "0.05"}},
		{"bad resolution", []string{"remesh", inPath, "-resolution", "4"}},
		{"negative voxel-size", []string{"remesh", inPath, "-voxel-size", "-0.1"}},
		{"negative smooth", []string{"remesh", inPath, "-smooth", "-1"}},
		{"negative target-tris", []string{"remesh", inPath, "-target-tris", "-10"}},
		{"bad output ext", []string{"remesh", inPath, "-o", filepath.Join(dir, "out.txt")}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := cliassetgraph.Run(tc.args, nil, &stdout, &stderr)
			if code != clicore.ExitUsage {
				t.Errorf("args %v: got exit %d, want %d (stderr=%s)", tc.args, code, clicore.ExitUsage, stderr.String())
			}
		})
	}
}
