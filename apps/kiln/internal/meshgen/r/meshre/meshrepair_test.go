package meshre

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func mrprWriteDirtyTestGLB(t *testing.T, path string) {
	t.Helper()
	pos := []math3d.Vec3{
		{X: -1, Y: -1, Z: -1},       // 0
		{X: 1, Y: -1, Z: -1},        // 1
		{X: 1, Y: 1, Z: -1},         // 2
		{X: -1, Y: 1, Z: -1},        // 3
		{X: -1, Y: -1, Z: 1},        // 4
		{X: 1, Y: -1, Z: 1},         // 5
		{X: 1, Y: 1, Z: 1},          // 6
		{X: -1, Y: 1, Z: 1},         // 7
		{X: -1, Y: -1, Z: 1 + 1e-6}, // 8: duplicate of 4
		{X: 0, Y: -1, Z: -1},        // 9: collinear midpoint
		{X: 10, Y: 0, Z: 0},         // 10: orphan
		{X: 12, Y: 0, Z: 0},         // 11: orphan
		{X: 14, Y: 0, Z: 0},         // 12: orphan
	}
	idx := []uint32{
		8, 6, 5, 4, 7, 6, // +Z (inverted)
		1, 3, 0, 1, 2, 3, // -Z (inverted)
		5, 2, 1, 5, 6, 2, // +X (inverted)
		0, 7, 4, 0, 3, 7, // -X (inverted)
		7, 2, 6, 7, 3, 2, // +Y (inverted)
		0, 5, 1, 0, 4, 5, // -Y (inverted)
		0, 0, 1, // degenerate 1
		0, 9, 1, // degenerate 2
		4, 7, 6, // duplicate tri
	}
	nrm := make([]math3d.Vec3, len(pos))
	uvs := make([]math3d.Vec2, len(pos))
	for i := range pos {
		p := pos[i]
		l := float32(math.Sqrt(float64(p.X*p.X + p.Y*p.Y + p.Z*p.Z)))
		if l > 0 {
			nrm[i] = math3d.Vec3{X: p.X / l, Y: p.Y / l, Z: p.Z / l}
		} else {
			nrm[i] = math3d.Vec3{Y: 1}
		}
		uvs[i] = math3d.Vec2{X: 0.5, Y: 0.5}
	}
	nrm[0] = math3d.Vec3{X: 1e-7, Y: 0, Z: 0}

	root := scene3d.NewNode("root")
	n := scene3d.NewNode("dirty_cube")
	n.SetParent(root, false)
	b := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"dirty_cube": n},
		Drawables: []*scenemodel.Drawable{{
			Node:   n,
			Object: "dirty_cube",
			Parts: []scenemodel.Part{{
				MeshID:     1,
				MaterialID: 1,
				Material:   scenemodel.Material{Name: "mat", BaseColor: math3d.Vec4{X: 0.7, Y: 0.7, Z: 0.7, W: 1}},
				Mesh:       render3d.Mesh{Positions: pos, Normals: nrm, UVs: uvs, Indices: idx},
			}},
		}},
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(b, nil)
	if err != nil {
		t.Fatalf("ExportGLB: %v", err)
	}
	if err := os.WriteFile(path, glbBytes, 0o644); err != nil {
		t.Fatalf("write dirty GLB: %v", err)
	}
}

func TestMeshRepairCLI(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "dirty.glb")
	outPath := filepath.Join(dir, "repaired.glb")
	mrprWriteDirtyTestGLB(t, inPath)

	var stdout, stderr bytes.Buffer
	code := Run([]string{"meshrepair", inPath, "-o", outPath, "-json"}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("kiln meshrepair exited %d: stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var got mrprResult
	if err := json.Unmarshal(stdout.Bytes(), &got); err != nil {
		t.Fatalf("unmarshal JSON: %v\nstdout=%s", err, stdout.String())
	}
	if !got.OK || got.Command != "meshrepair" {
		t.Fatalf("unexpected header: ok=%v cmd=%q", got.OK, got.Command)
	}
	if got.Output != outPath {
		t.Fatalf("output = %q, want %q", got.Output, outPath)
	}
	if got.InputVertices != 13 || got.OutputVertices != 8 {
		t.Fatalf("verts = %d -> %d, want 13 -> 8", got.InputVertices, got.OutputVertices)
	}
	if got.InputTriangles != 15 || got.OutputTriangles != 12 {
		t.Fatalf("tris = %d -> %d, want 15 -> 12", got.InputTriangles, got.OutputTriangles)
	}
	if got.WeldedVertices != 1 {
		t.Fatalf("weldedVertices = %d, want 1", got.WeldedVertices)
	}
	if got.RemovedDegenerateTris != 2 {
		t.Fatalf("removedDegenerateTris = %d, want 2", got.RemovedDegenerateTris)
	}
	if got.RemovedDuplicateTris != 1 {
		t.Fatalf("removedDuplicateTris = %d, want 1", got.RemovedDuplicateTris)
	}
	if got.RemovedUnusedVerts < 3 {
		t.Fatalf("removedUnusedVerts = %d, want >= 3", got.RemovedUnusedVerts)
	}
	if got.FixedNormals < 0 {
		t.Fatalf("fixedNormals = %d, want >= 0", got.FixedNormals)
	}
	if got.FlippedComponents != 1 {
		t.Fatalf("flippedComponents = %d, want 1", got.FlippedComponents)
	}

	raw, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read output GLB: %v", err)
	}
	if _, err := gltf.Load(raw, nil); err != nil {
		t.Fatalf("gltf.Load output GLB: %v", err)
	}

	// Text mode output.
	outText := filepath.Join(dir, "repaired-text.glb")
	stdout.Reset()
	stderr.Reset()
	code = Run([]string{"meshrepair", inPath, "-o", outText}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("kiln meshrepair text mode exited %d: stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "flipped-components=1") {
		t.Fatalf("unexpected text output: %s", stdout.String())
	}
}

func TestMeshRepairCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.glb")
	outPath := filepath.Join(dir, "out.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"no_args", []string{"meshrepair", "-o", outPath}},
		{"too_many_args", []string{"meshrepair", "-o", outPath, "a.glb", "b.glb"}},
		{"missing_output", []string{"meshrepair", inPath}},
		{"neg_weld", []string{"meshrepair", "-o", outPath, "-weld", "-1", inPath}},
		{"neg_area_eps", []string{"meshrepair", "-o", outPath, "-area-eps", "-0.1", inPath}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := Run(tc.args, nil, &stdout, &stderr); code != ExitUsage {
				t.Fatalf("Run(%v) = %d, want ExitUsage (%d); stderr=%s", tc.args, code, ExitUsage, stderr.String())
			}
		})
	}
}
