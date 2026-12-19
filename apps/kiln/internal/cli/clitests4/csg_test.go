package clitests4

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
)

func TestCSGCLIBooleansAndBevel(t *testing.T) {
	dir := t.TempDir()
	basePath := filepath.Join(dir, "base.glb")
	toolPath := filepath.Join(dir, "tool.glb")

	// Base: 2x2x2 cube centered at origin (volume = 8).
	base, err := cadcore.Box(2, 2, 2)
	if err != nil {
		t.Fatalf("cad.Box(base): %v", err)
	}
	clitest1.WriteCADPolyGLB(t, basePath, "base", base)

	// Tool: 1x1x1 cube centered at (1, 0, 0) (volume = 1, overlap with base = 0.5).
	tool, err := cadcore.Box(1, 1, 1)
	if err != nil {
		t.Fatalf("cad.Box(tool): %v", err)
	}
	tool.Transform(cadcore.Mat4Translate(cadcore.Vec3{X: 1, Y: 0, Z: 0}))
	clitest1.WriteCADPolyGLB(t, toolPath, "tool", tool)

	for _, tc := range []struct {
		op      string
		wantVol float64
	}{
		{"subtract", 7.5},
		{"union", 8.5},
		{"intersect", 0.5},
	} {
		outPath := filepath.Join(dir, tc.op+".glb")
		var stdout, stderr bytes.Buffer
		code := cliassetgraph.Run([]string{"csg", basePath, "-op", tc.op, "-tool", toolPath, "-o", outPath, "-json"}, nil, &stdout, &stderr)
		if code != clicore.ExitOK {
			t.Fatalf("csg %s exit=%d stderr=%s stdout=%s", tc.op, code, stderr.String(), stdout.String())
		}
		var res cliassemble3.CsgResult
		if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
			t.Fatalf("unmarshal %s: %v\n%s", tc.op, err, stdout.String())
		}
		if !res.OK || !res.Watertight {
			t.Fatalf("csg %s not ok/watertight: %+v", tc.op, res)
		}
		if math.Abs(res.Volume-tc.wantVol) > 1e-3 {
			t.Errorf("csg %s volume = %v, want %v", tc.op, res.Volume, tc.wantVol)
		}
		if _, err := os.Stat(outPath); err != nil {
			t.Errorf("csg %s output missing: %v", tc.op, err)
		}
	}

	// Bevel the 2x2x2 cube.
	bevPath := filepath.Join(dir, "beveled.glb")
	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{"csg", basePath, "-op", "bevel", "-bevel-width", "0.1", "-bevel-segments", "2", "-bevel-angle", "30", "-o", bevPath, "-json"}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("csg bevel exit=%d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var bevRes cliassemble3.CsgResult
	if err := json.Unmarshal(stdout.Bytes(), &bevRes); err != nil {
		t.Fatalf("unmarshal bevel: %v", err)
	}
	if !bevRes.OK || !bevRes.Watertight || bevRes.BevelEdges != 12 {
		t.Fatalf("unexpected bevel result: %+v", bevRes)
	}
	if bevRes.Volume >= 8.0 || bevRes.Volume <= 7.0 {
		t.Errorf("bevel volume = %v, expected in (7.0, 8.0)", bevRes.Volume)
	}

	// Export to OBJ as well.
	objPath := filepath.Join(dir, "beveled.obj")
	stdout.Reset()
	stderr.Reset()
	code = cliassetgraph.Run([]string{"csg", basePath, "-op", "bevel", "-bevel-width", "0.1", "-o", objPath, "-json"}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("csg bevel obj exit=%d stderr=%s", code, stderr.String())
	}
	if _, err := os.Stat(objPath); err != nil {
		t.Errorf("expected obj output: %v", err)
	}
}

func TestCSGCLIUsageErrors(t *testing.T) {
	cases := [][]string{
		{"csg"},
		{"csg", "a.glb"},
		{"csg", "a.glb", "-op", "bogus"},
		{"csg", "a.glb", "-op", "subtract"},
		{"csg", "a.glb", "-op", "bevel"},
		{"csg", "a.glb", "-op", "bevel", "-tool", "b.glb", "-bevel-width", "0.1"},
		{"csg", "a.glb", "-op", "bevel", "-bevel-width", "0.1", "-bevel-segments", "0"},
		{"csg", "a.glb", "-op", "bevel", "-bevel-width", "0.1", "-bevel-angle", "200"},
	}
	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := cliassetgraph.Run(args, nil, &stdout, &stderr); code != clicore.ExitUsage {
			t.Errorf("Run(%v) = %d, want ExitUsage (%d); stderr=%s", args, code, clicore.ExitUsage, stderr.String())
		}
	}
}
