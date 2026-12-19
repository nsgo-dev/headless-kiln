package clitests10

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitintmask"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

func TestStackCLIGLBAndJSON(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "quad.glb")
	stackPath := filepath.Join(dir, "pipe.modifiers.yaml")
	outGLB := filepath.Join(dir, "out.glb")
	outOBJ := filepath.Join(dir, "out.obj")
	outSTL := filepath.Join(dir, "out.stl")

	mesh := render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: 0.2, Y: 0, Z: 0},
			{X: 0.2, Y: 0, Z: 1},
			{X: 1.2, Y: 0, Z: 1},
			{X: 1.2, Y: 0, Z: 0},
		},
		Normals: []math3d.Vec3{
			{Y: 1}, {Y: 1}, {Y: 1}, {Y: 1},
		},
		Indices: []uint32{0, 1, 2, 0, 2, 3},
	}
	clitest3.WriteTestGLB(t, inPath, "quad", mesh, nil)

	stackYAML := `
vertexGroups:
  upper:
    type: height
    minY: 0.4
    maxY: 1.0
modifiers:
  - type: weld
    distance: 0.001
  - type: mirror
    axis: x
  - type: solidify
    thickness: 0.2
    offset: 0
  - type: displace
    kind: fbm
    strength: 0.05
    scale: 2.0
    mask: upper
  - type: smooth
    iterations: 2
    enabled: false
  - type: array
    count: 2
    offset: [3.0, 0, 0]
  - type: weighted_normal
    mode: area-angle
`
	if err := os.WriteFile(stackPath, []byte(stackYAML), 0o644); err != nil {
		t.Fatalf("write stack yaml: %v", err)
	}

	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{"stack", inPath, "-stack", stackPath, "-o", outGLB, "-json"}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("stack exit=%d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var res clitintmask.StackResult
	if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !res.OK || res.Command != "stack" || res.Format != "glb" || res.Bytes == 0 {
		t.Fatalf("unexpected result: %+v", res)
	}
	if len(res.Steps) != 7 {
		t.Fatalf("steps len = %d, want 7", len(res.Steps))
	}
	if res.Steps[3].Mask != "upper" || !res.Steps[3].Enabled {
		t.Fatalf("step 3 = %+v, want enabled with mask=upper", res.Steps[3])
	}
	if res.Steps[4].Enabled {
		t.Fatalf("step 4 should be disabled: %+v", res.Steps[4])
	}
	if res.Steps[5].Triangles != res.Steps[4].Triangles*2 {
		t.Fatalf("array step 5 triangles = %d, want %d", res.Steps[5].Triangles, res.Steps[4].Triangles*2)
	}

	// Reload exported GLB.
	reloaded, ds, err := climesh.LoadMeshInput(outGLB)
	if err != nil || (len(ds) > 0 && reloaded == nil) {
		t.Fatalf("reload output glb: %v", err)
	}
	if gotV := len(reloaded.Built.Drawables[0].Parts[0].Mesh.Positions); gotV != res.AfterVertices {
		t.Fatalf("reloaded vertices = %d, want %d", gotV, res.AfterVertices)
	}

	// Export to OBJ and STL.
	for _, outPath := range []string{outOBJ, outSTL} {
		stdout.Reset()
		stderr.Reset()
		if code := cliassetgraph.Run([]string{"stack", inPath, "-stack", stackPath, "-o", outPath}, nil, &stdout, &stderr); code != clicore.ExitOK {
			t.Fatalf("stack %s exit=%d stderr=%s", outPath, code, stderr.String())
		}
		info, err := os.Stat(outPath)
		if err != nil || info.Size() == 0 {
			t.Fatalf("expected non-empty output %s: err=%v", outPath, err)
		}
	}
}

func TestStackCLIValidationErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "box.glb")
	clitest3.WriteTestGLB(t, inPath, "box", render3d.Mesh{
		Positions: []math3d.Vec3{{X: 0, Y: 0, Z: 0}, {X: 1, Y: 0, Z: 0}, {X: 0, Y: 1, Z: 0}},
		Indices:   []uint32{0, 1, 2},
	}, nil)

	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run([]string{"stack", inPath}, nil, &stdout, &stderr); code != clicore.ExitUsage {
		t.Fatalf("missing -stack: exit=%d, want %d", code, clicore.ExitUsage)
	}

	badStack := filepath.Join(dir, "bad.modifiers.yaml")
	if err := os.WriteFile(badStack, []byte("modifiers:\n  - type: smooth\n    mask: nope\n"), 0o644); err != nil {
		t.Fatalf("write bad stack: %v", err)
	}
	stdout.Reset()
	stderr.Reset()
	if code := cliassetgraph.Run([]string{"stack", inPath, "-stack", badStack, "-json"}, nil, &stdout, &stderr); code != clicore.ExitFailed {
		t.Fatalf("bad stack: exit=%d, want %d", code, clicore.ExitFailed)
	}
	var res clicore.JSONResult
	if err := json.Unmarshal(stdout.Bytes(), &res); err != nil || res.OK {
		t.Fatalf("expected JSON failure envelope, got err=%v body=%s", err, stdout.String())
	}
}
