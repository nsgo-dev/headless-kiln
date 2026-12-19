package clitests8

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clipose"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
)

func TestNormalXferCLI(t *testing.T) {
	dir := t.TempDir()
	spherePath := filepath.Join(dir, "sphere.glb")
	boxPath := filepath.Join(dir, "box.glb")

	clitest3.WriteTestGLB(t, spherePath, "sphere", clitest3.MakeShrinkwrapSphere(1.2, 20, 28), nil)
	clitest3.WriteTestGLB(t, boxPath, "box", clitest2.MakeMeshDiffBoxMesh([3]float32{-0.8, -0.8, -0.8}, [3]float32{0.8, 0.8, 0.8}), nil)

	// 1. Default mode with -source -> nearest-surface + JSON + GLB round-trip + determinism.
	outA := filepath.Join(dir, "xfer-a.glb")
	outB := filepath.Join(dir, "xfer-b.glb")
	code, stA, stderr := clitest1.RunCapture(t, "normalxfer", boxPath, "-source", spherePath, "-o", outA, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("normalxfer nearest-surface A: exit %d, stderr=%s", code, stderr)
	}
	var resA clipose.NormalxferResult
	clitest1.DecodeOne(t, stA, &resA)
	if !resA.OK || resA.Command != "normalxfer" || resA.Mode != "nearest-surface" {
		t.Fatalf("unexpected nearest-surface result: %+v", resA)
	}
	if resA.VerticesTotal == 0 || resA.VerticesTransferred != resA.VerticesTotal || resA.VerticesSkipped != 0 {
		t.Fatalf("unexpected nearest-surface counts: %+v", resA)
	}
	if resA.MeanAngleDeltaDeg <= 5.0 {
		t.Fatalf("expected meanAngleDeltaDeg > 5, got %.3f", resA.MeanAngleDeltaDeg)
	}

	code, _, stderr = clitest1.RunCapture(t, "normalxfer", boxPath, "-source", spherePath, "-o", outB, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("normalxfer nearest-surface B: exit %d, stderr=%s", code, stderr)
	}
	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read outA: %v", err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read outB: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("expected byte-identical deterministic GLB output")
	}

	// 2. Radial mode (no -source needed) + reload verification.
	outRadial := filepath.Join(dir, "radial.glb")
	code, stRadial, stderr := clitest1.RunCapture(t, "normalxfer", boxPath, "-mode", "radial", "-o", outRadial, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("normalxfer radial: exit %d, stderr=%s", code, stderr)
	}
	var resRadial clipose.NormalxferResult
	clitest1.DecodeOne(t, stRadial, &resRadial)
	if !resRadial.OK || resRadial.Mode != "radial" || resRadial.VerticesTransferred != resRadial.VerticesTotal {
		t.Fatalf("unexpected radial result: %+v", resRadial)
	}
	reloaded, _, err := climesh.LoadMeshInput(outRadial)
	if err != nil || reloaded == nil {
		t.Fatalf("reload radial glb: %v", err)
	}
	mesh := reloaded.Built.Drawables[0].Parts[0].Mesh
	for i, pos := range mesh.Positions {
		pl := math.Sqrt(float64(pos.X)*float64(pos.X) + float64(pos.Y)*float64(pos.Y) + float64(pos.Z)*float64(pos.Z))
		nm := mesh.Normals[i]
		dot := (float64(pos.X)*float64(nm.X) + float64(pos.Y)*float64(nm.Y) + float64(pos.Z)*float64(nm.Z)) / pl
		if dot <= 0.999 {
			t.Fatalf("reloaded radial vertex %d: dot = %.6f, want > 0.999", i, dot)
		}
	}

	// 3. Hemisphere mode with custom -up-bias and text output (non-JSON).
	outHemi := filepath.Join(dir, "hemi.glb")
	code, stdoutHemi, stderr := clitest1.RunCapture(t, "normalxfer", boxPath, "-mode", "hemisphere", "-up-bias", "0.5", "-o", outHemi)
	if code != clicore.ExitOK {
		t.Fatalf("normalxfer hemisphere: exit %d, stderr=%s", code, stderr)
	}
	if len(stdoutHemi) == 0 {
		t.Fatalf("expected non-empty stdout summary")
	}
	reloadedHemi, _, err := climesh.LoadMeshInput(outHemi)
	if err != nil || reloadedHemi == nil {
		t.Fatalf("reload hemi glb: %v", err)
	}
	for i, nm := range reloadedHemi.Built.Drawables[0].Parts[0].Mesh.Normals {
		if nm.Y <= 0 {
			t.Fatalf("reloaded hemisphere vertex %d: Y = %.6f, want > 0", i, nm.Y)
		}
	}

	// 4. Usage errors.
	// Missing positional arg.
	code, _, _ = clitest1.RunCapture(t, "normalxfer", "-o", outRadial)
	if code != clicore.ExitUsage {
		t.Fatalf("expected ExitUsage for 0 args, got %d", code)
	}
	// Missing required -o.
	code, _, _ = clitest1.RunCapture(t, "normalxfer", boxPath, "-mode", "radial")
	if code != clicore.ExitUsage {
		t.Fatalf("expected ExitUsage for missing -o, got %d", code)
	}
	// nearest-surface without -source.
	code, _, _ = clitest1.RunCapture(t, "normalxfer", boxPath, "-mode", "nearest-surface", "-o", outRadial)
	if code != clicore.ExitUsage {
		t.Fatalf("expected ExitUsage for nearest-surface without -source, got %d", code)
	}
	// Invalid -mode.
	code, _, _ = clitest1.RunCapture(t, "normalxfer", boxPath, "-mode", "bogus", "-o", outRadial)
	if code != clicore.ExitUsage {
		t.Fatalf("expected ExitUsage for bogus mode, got %d", code)
	}
	// Invalid -blend.
	code, _, _ = clitest1.RunCapture(t, "normalxfer", boxPath, "-mode", "radial", "-blend", "1.5", "-o", outRadial)
	if code != clicore.ExitUsage {
		t.Fatalf("expected ExitUsage for blend > 1, got %d", code)
	}
	// Invalid -center.
	code, _, _ = clitest1.RunCapture(t, "normalxfer", boxPath, "-mode", "radial", "-center", "1,2", "-o", outRadial)
	if code != clicore.ExitUsage {
		t.Fatalf("expected ExitUsage for bad center, got %d", code)
	}
}
