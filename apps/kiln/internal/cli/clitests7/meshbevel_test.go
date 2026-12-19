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

func TestMeshBevelCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "crate.glb")
	outPath := filepath.Join(dir, "crate-bevel.glb")
	clitest2.MbvlModWriteTestCubeGLB(t, inPath)

	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run([]string{
		"meshbevel", inPath,
		"-width", "0.1",
		"-angle", "30",
		"-clamp-overlap",
		"-json",
		"-o", outPath,
	}, nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("meshbevel exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc clipose.MbvlModResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "meshbevel" || doc.Output != outPath ||
		doc.PrimitivesProcessed != 1 || doc.CreaseEdgesBeveled != 12 || doc.CornersFilled != 8 ||
		doc.TrianglesBefore != 12 || doc.TrianglesAfter != 44 ||
		math.Abs(doc.Width-0.1) > 1e-9 || math.Abs(doc.AngleDeg-30.0) > 1e-9 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	for axis := 0; axis < 3; axis++ {
		if math.Abs(doc.BoundsMin[axis]) > 1e-4 || math.Abs(doc.BoundsMax[axis]-1.0) > 1e-4 {
			t.Fatalf("unexpected bounds on axis %d: [%v, %v]", axis, doc.BoundsMin[axis], doc.BoundsMax[axis])
		}
	}

	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	if _, err := gltf.Load(data, nil); err != nil {
		t.Fatalf("gltf.Load output failed: %v", err)
	}

	// Plain text run with smooth normals.
	outSmooth := filepath.Join(dir, "crate-smooth.glb")
	stdout.Reset()
	stderr.Reset()
	if code := cliassetgraph.Run([]string{
		"meshbevel", inPath,
		"-width", "0.05",
		"-angle", "30",
		"-smooth-normals",
		"-o", outSmooth,
	}, nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("meshbevel plain exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outSmooth) || !strings.Contains(stdout.String(), "12->44 tris") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshBevelCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "crate.glb")
	outPath := filepath.Join(dir, "out.glb")
	clitest2.MbvlModWriteTestCubeGLB(t, inPath)

	cases := [][]string{
		{"meshbevel"},
		{"meshbevel", inPath},
		{"meshbevel", inPath, "-width", "0", "-o", outPath},
		{"meshbevel", inPath, "-width", "-0.05", "-o", outPath},
		{"meshbevel", inPath, "-width", "NaN", "-o", outPath},
		{"meshbevel", inPath, "-angle", "-1", "-o", outPath},
		{"meshbevel", inPath, "-angle", "181", "-o", outPath},
		{"meshbevel", inPath, "-angle", "Inf", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := cliassetgraph.Run(args, nil, &stdout, &stderr); code != clicore.ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, clicore.ExitUsage, stderr.String())
		}
	}
}
