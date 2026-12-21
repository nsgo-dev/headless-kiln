package clitests4

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climatops"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

func makeCLIEsplitWeldedCube() render3d.Mesh {
	pos := []math3d.Vec3{
		{X: -0.5, Y: -0.5, Z: -0.5},
		{X: 0.5, Y: -0.5, Z: -0.5},
		{X: 0.5, Y: 0.5, Z: -0.5},
		{X: -0.5, Y: 0.5, Z: -0.5},
		{X: -0.5, Y: -0.5, Z: 0.5},
		{X: 0.5, Y: -0.5, Z: 0.5},
		{X: 0.5, Y: 0.5, Z: 0.5},
		{X: -0.5, Y: 0.5, Z: 0.5},
	}
	nrm := make([]math3d.Vec3, len(pos))
	uvs := make([]math3d.Vec2, len(pos))
	for i, p := range pos {
		l := float32(math.Sqrt(float64(p.X*p.X + p.Y*p.Y + p.Z*p.Z)))
		nrm[i] = math3d.Vec3{X: p.X / l, Y: p.Y / l, Z: p.Z / l}
		uvs[i] = math3d.Vec2{X: p.X + 0.5, Y: p.Y + 0.5}
	}
	idx := []uint32{
		4, 5, 6, 4, 6, 7,
		1, 0, 3, 1, 3, 2,
		5, 1, 2, 5, 2, 6,
		0, 4, 7, 0, 7, 3,
		7, 6, 2, 7, 2, 3,
		0, 1, 5, 0, 5, 4,
	}
	return render3d.Mesh{Positions: pos, Normals: nrm, UVs: uvs, Indices: idx}
}

func TestEdgeSplitCLI(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "cube.glb")
	clitest2.WriteTransformedTestGLB(t, inPath, "cube", makeCLIEsplitWeldedCube(), math3d.TransformIdentity())

	// 1. Default 30-degree split via -json.
	out30 := filepath.Join(dir, "cube-30.glb")
	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{"edgesplit", inPath, "-angle", "30", "-o", out30, "-json"}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("kiln edgesplit -angle 30 exit=%d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var doc30 climatops.EdgesplitResult
	if err := json.Unmarshal(stdout.Bytes(), &doc30); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc30.OK || doc30.Command != "edgesplit" {
		t.Fatalf("unexpected header: %+v", doc30)
	}
	if doc30.VerticesBefore != 8 || doc30.VerticesAfter != 24 || doc30.SharpEdges != 12 || doc30.SmoothEdges != 6 {
		t.Fatalf("unexpected 30deg report: %+v", doc30.EdgeSplitReport)
	}
	if doc30.Bytes == 0 {
		t.Fatalf("expected non-zero GLB bytes")
	}

	reloaded, ds, err := climesh.LoadMeshInput(out30)
	if err != nil || len(ds) > 0 || reloaded == nil || reloaded.Built == nil {
		t.Fatalf("reload split GLB failed: err=%v ds=%v", err, ds)
	}
	if got := len(reloaded.Built.Drawables[0].Parts[0].Mesh.Positions); got != 24 {
		t.Fatalf("reloaded GLB vertex count = %d, want 24", got)
	}

	// 2. 100-degree threshold keeps cube smooth (8 vertices, 0 sharp edges).
	out100 := filepath.Join(dir, "cube-100.glb")
	stdout.Reset()
	stderr.Reset()
	code = cliassetgraph.Run([]string{"edgesplit", inPath, "-angle", "100", "-o", out100, "-json"}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("kiln edgesplit -angle 100 exit=%d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var doc100 climatops.EdgesplitResult
	if err := json.Unmarshal(stdout.Bytes(), &doc100); err != nil {
		t.Fatalf("unmarshal 100deg json: %v", err)
	}
	if doc100.VerticesAfter != 8 || doc100.SharpEdges != 0 {
		t.Fatalf("unexpected 100deg report: %+v", doc100.EdgeSplitReport)
	}

	// 2b. -weight uniform (from the former kiln meshcrease) is reported back.
	stdout.Reset()
	stderr.Reset()
	code = cliassetgraph.Run([]string{"edgesplit", inPath, "-angle", "100", "-weight", "uniform", "-o", filepath.Join(dir, "cube-uniform.glb"), "-json"}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("kiln edgesplit -weight uniform exit=%d stderr=%s", code, stderr.String())
	}
	var docUniform climatops.EdgesplitResult
	if err := json.Unmarshal(stdout.Bytes(), &docUniform); err != nil {
		t.Fatalf("unmarshal uniform json: %v", err)
	}
	if docUniform.Weight != "uniform" || docUniform.VerticesAfter != 8 {
		t.Fatalf("unexpected uniform report: %+v", docUniform.EdgeSplitReport)
	}

	// 3. Plain-text output without -json and byte determinism check.
	outDet := filepath.Join(dir, "cube-30-b.glb")
	stdout.Reset()
	stderr.Reset()
	code = cliassetgraph.Run([]string{"edgesplit", inPath, "-angle", "30", "-o", outDet}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("plain edgesplit exit=%d stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "sharp=12") {
		t.Fatalf("expected summary in stdout, got %q", stdout.String())
	}
	b1, err := os.ReadFile(out30)
	if err != nil {
		t.Fatalf("read out30: %v", err)
	}
	b2, err := os.ReadFile(outDet)
	if err != nil {
		t.Fatalf("read outDet: %v", err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("CLI GLB output not deterministic (%d vs %d bytes)", len(b1), len(b2))
	}

	// 4. Invalid flag errors.
	badCases := []struct {
		name string
		args []string
	}{
		{"negative-angle", []string{"edgesplit", inPath, "-angle", "-5", "-o", out30}},
		{"angle-over-180", []string{"edgesplit", inPath, "-angle", "181", "-o", out30}},
		{"missing-input", []string{"edgesplit", "-o", out30}},
		{"bad-output-ext", []string{"edgesplit", inPath, "-o", filepath.Join(dir, "out.txt")}},
		{"bad-weight", []string{"edgesplit", inPath, "-weight", "cotangent", "-o", out30}},
		{"weld-and-split-uv-seams", []string{"edgesplit", inPath, "-weld-uv-seams", "-split-uv-seams", "-o", out30}},
	}
	for _, tc := range badCases {
		t.Run(tc.name, func(t *testing.T) {
			var outBuf, errBuf bytes.Buffer
			if c := cliassetgraph.Run(tc.args, nil, &outBuf, &errBuf); c != clicore.ExitUsage {
				t.Fatalf("%s: exit=%d, want ExitUsage (%d); stderr=%s", tc.name, c, clicore.ExitUsage, errBuf.String())
			}
		})
	}
}
