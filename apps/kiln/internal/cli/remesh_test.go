package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/cloth/sceneclothedit2"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/export/sceneexportglb"
)

func writeRemeshTestGLB(t *testing.T, path string, withColors bool) {
	t.Helper()
	h := float32(0.5)
	pos := []math3d.Vec3{
		{X: -h, Y: -h, Z: -h}, {X: +h, Y: -h, Z: -h}, {X: +h, Y: +h, Z: -h}, {X: -h, Y: +h, Z: -h},
		{X: -h, Y: -h, Z: +h}, {X: +h, Y: -h, Z: +h}, {X: +h, Y: +h, Z: +h}, {X: -h, Y: +h, Z: +h},
	}
	nrm := make([]math3d.Vec3, len(pos))
	for i, p := range pos {
		nrm[i] = p.Norm()
	}
	idx := []uint32{
		0, 2, 1, 0, 3, 2,
		4, 5, 6, 4, 6, 7,
		0, 4, 7, 0, 7, 3,
		1, 2, 6, 1, 6, 5,
		0, 1, 5, 0, 5, 4,
		3, 7, 6, 3, 6, 2,
	}
	part := scenemodel.Part{
		Mesh: render3d.Mesh{
			Positions: pos,
			Normals:   nrm,
			Indices:   idx,
		},
		Material: scenemodel.Material{
			BaseColor: math3d.Vec4{X: 0.8, Y: 0.8, Z: 0.8, W: 1},
			Roughness: 0.5,
		},
	}
	if withColors {
		cols := make([]math3d.Vec4, len(pos))
		for i, p := range pos {
			if p.X >= 0 {
				cols[i] = math3d.Vec4{X: 1, Y: 0, Z: 0, W: 1}
			} else {
				cols[i] = math3d.Vec4{X: 0, Y: 0, Z: 1, W: 1}
			}
		}
		part.VertexColors = cols
	}
	sc := sceneclothedit2.WrapSculptAsScene("cube", []scenemodel.Part{part})
	data, err := sceneexportglb.EncodeGLBFull(sc.Built, nil)
	if err != nil {
		t.Fatalf("EncodeGLBFull: %v", err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatalf("write test glb: %v", err)
	}
}

func TestRemeshCLI(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "cube.glb")
	outPath := filepath.Join(dir, "cube-remeshed.glb")
	writeRemeshTestGLB(t, inPath, true)

	var stdout, stderr bytes.Buffer
	code := Run([]string{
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
	if code != ExitOK {
		t.Fatalf("kiln remesh exited %d: stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var res remeshResult
	if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
		t.Fatalf("decode json: %v\nraw: %s", err, stdout.String())
	}
	if !res.OK || res.Command != "remesh" {
		t.Fatalf("unexpected envelope: %+v", res.result)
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
	reloaded, ds, err := loadMeshInput(outPath)
	if err != nil || reloaded == nil || len(reloaded.Built.Drawables) == 0 {
		t.Fatalf("reload output glb failed: err=%v diags=%v", err, ds)
	}
}

func TestRemeshCLIVoxelSizeAndOBJ(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "cube.glb")
	outPath := filepath.Join(dir, "cube.obj")
	writeRemeshTestGLB(t, inPath, false)

	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"remesh", inPath,
		"-o", outPath,
		"-voxel-size", "0.08",
		"-smooth", "0",
		"-json",
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("kiln remesh obj exited %d: stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var res remeshResult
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
	writeRemeshTestGLB(t, inPath, false)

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
			code := Run(tc.args, nil, &stdout, &stderr)
			if code != ExitUsage {
				t.Errorf("args %v: got exit %d, want %d (stderr=%s)", tc.args, code, ExitUsage, stderr.String())
			}
		})
	}
}
