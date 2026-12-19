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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest4"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshBridgeCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "rings.glb")
	outPath := filepath.Join(dir, "bridged.glb")
	clitest4.MbrgCLIWriteTwoRingsGLB(t, inPath, 12)

	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run([]string{
		"meshbridge", inPath,
		"-segments", "4",
		"-smooth", "0.5",
		"-twist", "1",
		"-recompute-normals=true",
		"-json",
		"-o", outPath,
	}, nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("meshbridge exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc clipose.MbrgResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "meshbridge" || doc.Output != outPath ||
		doc.DetectedLoops != 2 || doc.BridgedPairs != 1 || doc.AddedTriangles != 96 ||
		doc.OutputTriangles != doc.InputTriangles+96 || doc.Segments != 4 ||
		math.Abs(doc.Smooth-0.5) > 1e-6 || doc.Twist != 1 {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	if _, err := gltf.Load(data, nil); err != nil {
		t.Fatalf("gltf.Load output failed: %v", err)
	}

	// Plain text run.
	outPlain := filepath.Join(dir, "bridged-plain.glb")
	stdout.Reset()
	stderr.Reset()
	if code := cliassetgraph.Run([]string{
		"meshbridge", inPath,
		"-segments", "1",
		"-o", outPlain,
	}, nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("meshbridge plain exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outPlain) || !strings.Contains(stdout.String(), "+24 tris") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshBridgeCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "rings.glb")
	outPath := filepath.Join(dir, "out.glb")
	clitest4.MbrgCLIWriteTwoRingsGLB(t, inPath, 12)

	cases := [][]string{
		{"meshbridge"},
		{"meshbridge", inPath},
		{"meshbridge", inPath, "-segments", "0", "-o", outPath},
		{"meshbridge", inPath, "-segments", "65", "-o", outPath},
		{"meshbridge", inPath, "-smooth", "1.5", "-o", outPath},
		{"meshbridge", inPath, "-smooth", "-1.5", "-o", outPath},
		{"meshbridge", inPath, "-smooth", "NaN", "-o", outPath},
	}
	for i, args := range cases {
		var stdout, stderr bytes.Buffer
		code := cliassetgraph.Run(args, nil, &stdout, &stderr)
		if code != clicore.ExitUsage {
			t.Fatalf("case %d (%v): expected ExitUsage (%d), got %d (stderr=%s)", i, args, clicore.ExitUsage, code, stderr.String())
		}
	}

	// Missing input file should return ExitFailed and valid JSON failure envelope with -json.
	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{"meshbridge", filepath.Join(dir, "missing.glb"), "-o", outPath, "-json"}, nil, &stdout, &stderr)
	if code != clicore.ExitFailed {
		t.Fatalf("missing file: expected ExitFailed, got %d", code)
	}
	var doc clicore.JSONResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal failure json: %v\n%s", err, stdout.String())
	}
	if doc.OK || doc.Command != "meshbridge" || doc.Error == "" {
		t.Fatalf("unexpected failure json doc: %+v", doc)
	}
}
