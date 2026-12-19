package clitests7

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clipose"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshSpherizeCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "cube.glb")
	outSphere := filepath.Join(dir, "cube-sphere.glb")
	clitest2.MsphWriteTestCubeGLB(t, inPath)

	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run([]string{
		"meshspherize", inPath,
		"-shape", "sphere",
		"-factor", "1",
		"-radius", "1",
		"-center", "bounds",
		"-recompute-normals",
		"-json",
		"-o", outSphere,
	}, nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("meshspherize exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc clipose.MsphResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "meshspherize" || doc.Output != outSphere ||
		doc.PrimitivesProcessed != 1 || doc.VerticesProcessed != 36 ||
		doc.Shape != "sphere" || math.Abs(doc.Factor-1.0) > 1e-9 ||
		math.Abs(doc.TargetRadius-1.0) > 1e-6 || math.Abs(doc.MeanRadiusAfter-1.0) > 1e-5 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.MaxDisplacement <= 0 {
		t.Fatalf("expected positive maxDisplacement, got %v", doc.MaxDisplacement)
	}

	data, err := os.ReadFile(outSphere)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	if _, err := gltf.Load(data, nil); err != nil {
		t.Fatalf("gltf.Load output failed: %v", err)
	}

	// Plain text run with cylinder shape.
	outCyl := filepath.Join(dir, "cube-cyl.glb")
	stdout.Reset()
	stderr.Reset()
	if code := cliassetgraph.Run([]string{
		"meshspherize", inPath,
		"-shape", "cylinder",
		"-axis", "y",
		"-radius", "1.5",
		"-axes", "xz",
		"-o", outCyl,
	}, nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("meshspherize cylinder exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outCyl) || !strings.Contains(stdout.String(), "shape=cylinder") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshSpherizeCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "cube.glb")
	outPath := filepath.Join(dir, "out.glb")
	clitest2.MsphWriteTestCubeGLB(t, inPath)

	cases := [][]string{
		{"meshspherize"},
		{"meshspherize", inPath},
		{"meshspherize", inPath, "-shape", "cone", "-o", outPath},
		{"meshspherize", inPath, "-factor", "2.5", "-o", outPath},
		{"meshspherize", inPath, "-factor", "-1.5", "-o", outPath},
		{"meshspherize", inPath, "-factor", "NaN", "-o", outPath},
		{"meshspherize", inPath, "-radius", "-1", "-o", outPath},
		{"meshspherize", inPath, "-radius", "NaN", "-o", outPath},
		{"meshspherize", inPath, "-axis", "w", "-o", outPath},
		{"meshspherize", inPath, "-axes", "xyw", "-o", outPath},
		{"meshspherize", inPath, "-axes", "", "-o", outPath},
		{"meshspherize", inPath, "-center", "world", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := cliassetgraph.Run(args, nil, &stdout, &stderr); code != clicore.ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, clicore.ExitUsage, stderr.String())
		}
	}

	// Missing input file should fail with ExitFailed.
	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run([]string{"meshspherize", filepath.Join(dir, "missing.glb"), "-o", outPath, "-json"}, nil, &stdout, &stderr); code != clicore.ExitFailed {
		t.Fatalf("missing file: got exit %d, want ExitFailed", code)
	}
}
