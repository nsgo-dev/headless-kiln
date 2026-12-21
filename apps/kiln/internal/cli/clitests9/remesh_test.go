package clitests9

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitintmask"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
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
		{"bad mode", []string{"remesh", inPath, "-mode", "quad"}},
		{"isotropic flag in voxel mode", []string{"remesh", inPath, "-target-edge", "0.1"}},
		{"voxel flag in isotropic mode", []string{"remesh", inPath, "-mode", "isotropic", "-resolution", "32"}},
		{"negative target-edge", []string{"remesh", inPath, "-mode", "isotropic", "-target-edge", "-0.5"}},
		{"no iterations", []string{"remesh", inPath, "-mode", "isotropic", "-iterations", "0"}},
		{"too many iterations", []string{"remesh", inPath, "-mode", "isotropic", "-iterations", "13"}},
		{"relax too strong", []string{"remesh", inPath, "-mode", "isotropic", "-relax", "0.9"}},
		{"triangle cap too low", []string{"remesh", inPath, "-mode", "isotropic", "-max-triangles", "50"}},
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

// TestRemeshCLIIsotropicKeepsOpenBorders evens out the edges of an open 2 m square made of two triangles: the result has more, shorter edges on the same surface, and its open border stays where it was.
func TestRemeshCLIIsotropicKeepsOpenBorders(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "quad.glb")
	quad := render3d.Mesh{
		Positions: []math3d.Vec3{{X: -1, Z: -1}, {X: 1, Z: -1}, {X: 1, Z: 1}, {X: -1, Z: 1}},
		Normals:   []math3d.Vec3{{Y: 1}, {Y: 1}, {Y: 1}, {Y: 1}},
		UVs:       []math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1}},
		Indices:   []uint32{0, 2, 1, 0, 3, 2},
	}
	clitest2.WriteTransformedTestGLB(t, inPath, "quad", quad, math3d.TransformIdentity())
	outPath := filepath.Join(dir, "quad-isotropic.glb")

	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run([]string{"remesh", inPath, "-mode", "isotropic", "-target-edge", "0.35", "-iterations", "3", "-relax", "0.25", "-o", outPath, "-json"}, nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("kiln remesh -mode isotropic exited %d: %s", code, stderr.String())
	}
	var res clitintmask.RemeshResult
	if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
		t.Fatalf("unmarshal: %v\n%s", err, stdout.String())
	}
	iso := res.Isotropic
	if iso == nil || iso.EdgesSplit == 0 || iso.TargetEdge != 0.35 || iso.Iterations != 3 || !iso.PreserveBorders {
		t.Fatalf("isotropic report %+v", iso)
	}
	if res.BeforeTriangles != 2 || res.Triangles <= res.BeforeTriangles || iso.MaxEdgeAfter >= 1 {
		t.Fatalf("triangles %d -> %d, longest edge %g: the square was not refined", res.BeforeTriangles, res.Triangles, iso.MaxEdgeAfter)
	}
	if res.Watertight || res.BoundaryEdges == 0 {
		t.Fatalf("watertight=%v with %d boundary edges, want the square's open border kept", res.Watertight, res.BoundaryEdges)
	}
	if res.Bounds.Min[0] != -1 || res.Bounds.Max[0] != 1 || res.Bounds.Min[2] != -1 || res.Bounds.Max[2] != 1 {
		t.Fatalf("bounds %v..%v, want the input's [-1, 1] square", res.Bounds.Min, res.Bounds.Max)
	}
	if res.Resolution != 0 || res.VoxelSize != 0 {
		t.Fatalf("isotropic run reports a voxel grid: resolution %d, voxel %g", res.Resolution, res.VoxelSize)
	}

	stdout.Reset()
	if code := cliassetgraph.Run([]string{"remesh", inPath, "-mode", "isotropic", "-o", filepath.Join(dir, "auto.glb")}, nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("kiln remesh -mode isotropic with the automatic edge length exited %d: %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "target edge") {
		t.Fatalf("text output %q does not report the target edge", stdout.String())
	}
}
