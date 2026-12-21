package clitests12

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitexpack"
)

func TestWaveCLI(t *testing.T) {
	dir := t.TempDir()
	gridPath := filepath.Join(dir, "plane.glb")
	clitest3.WriteTestGLB(t, gridPath, "plane", clitest3.MakeShrinkwrapGrid(-2, 2, -2, 2, 0, 12, 12), nil)

	// 1. Radial mode + JSON report + byte determinism.
	outA := filepath.Join(dir, "radial-a.glb")
	outB := filepath.Join(dir, "radial-b.glb")
	code, stA, stderr := clitest1.RunCapture(t, "wave", gridPath, "-mode", "radial", "-amplitude", "0.2", "-wavelength", "2.0", "-origin", "0,0,0", "-o", outA, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("wave radial A: exit %d, stderr=%s", code, stderr)
	}
	var resA clitexpack.WaveResult
	clitest1.DecodeOne(t, stA, &resA)
	if !resA.OK || resA.Command != "wave" || resA.Mode != "radial" || resA.Axis != "y" {
		t.Fatalf("unexpected radial result: %+v", resA)
	}
	if resA.VerticesTotal == 0 || resA.VerticesMoved == 0 {
		t.Fatalf("expected moved vertices, got %+v", resA)
	}
	if resA.MaxOffset > 0.2+1e-5 || resA.MinOffset < -0.2-1e-5 {
		t.Fatalf("offset range [%v, %v] exceeds amplitude 0.2", resA.MinOffset, resA.MaxOffset)
	}
	if resA.Bounds.Size[0] <= 0 || resA.Bounds.Size[1] <= 0 || resA.Bounds.Size[2] <= 0 {
		t.Fatalf("expected non-empty bounds, got %+v", resA.Bounds)
	}

	code, _, stderr = clitest1.RunCapture(t, "wave", gridPath, "-mode", "radial", "-amplitude", "0.2", "-wavelength", "2.0", "-origin", "0,0,0", "-o", outB, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("wave radial B: exit %d, stderr=%s", code, stderr)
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
		t.Fatalf("wave GLB output not deterministic")
	}

	// 2. Linear mode with dir-angle, phase, damping, and pin-boundaries.
	outLin := filepath.Join(dir, "linear.glb")
	code, stLin, stderr := clitest1.RunCapture(t, "wave", gridPath, "-mode", "linear", "-dir-angle", "45", "-amplitude", "0.15", "-wavelength", "1.5", "-phase", "0.5", "-damping", "0.2", "-pin-boundaries", "-o", outLin, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("wave linear: exit %d, stderr=%s", code, stderr)
	}
	var resLin clitexpack.WaveResult
	clitest1.DecodeOne(t, stLin, &resLin)
	if !resLin.OK || resLin.Mode != "linear" || math.Abs(resLin.Damping-0.2) > 1e-9 || resLin.VerticesMoved >= resLin.VerticesTotal {
		t.Fatalf("unexpected linear result: %+v", resLin)
	}

	// 3. Gerstner mode + text summary output.
	outGer := filepath.Join(dir, "gerstner.glb")
	code, stGer, stderr := clitest1.RunCapture(t, "wave", gridPath, "-mode", "gerstner", "-dir", "+x", "-amplitude", "0.18", "-wavelength", "2.0", "-falloff-radius", "3.0", "-o", outGer)
	if code != clicore.ExitOK {
		t.Fatalf("wave gerstner: exit %d, stderr=%s", code, stderr)
	}
	if stGer == "" {
		t.Fatalf("expected text summary on stdout")
	}

	// 4. Crossed mode: a grid of crests, its offsets bounded by the amplitude.
	outCross := filepath.Join(dir, "crossed.glb")
	code, stCross, stderr := clitest1.RunCapture(t, "wave", gridPath, "-mode", "crossed", "-amplitude", "0.25", "-wavelength", "2.0", "-pin-boundaries", "-o", outCross, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("wave crossed: exit %d, stderr=%s", code, stderr)
	}
	var resCross clitexpack.WaveResult
	clitest1.DecodeOne(t, stCross, &resCross)
	if !resCross.OK || resCross.Mode != "crossed" || resCross.VerticesMoved == 0 || resCross.MaxOffset > 0.25+1e-5 || resCross.MinOffset < -0.25-1e-5 {
		t.Fatalf("unexpected crossed result: %+v", resCross)
	}

	// 5. Usage errors.
	badCases := [][]string{
		{"wave"},
		{"wave", gridPath, gridPath},
		{"wave", gridPath, "-mode", "tsunami", "-o", outA},
		{"wave", gridPath, "-axis", "diagonal", "-o", outA},
		{"wave", gridPath, "-wavelength", "0", "-o", outA},
		{"wave", gridPath, "-wavelength", "-1.5", "-o", outA},
		{"wave", gridPath, "-damping", "-0.1", "-o", outA},
		{"wave", gridPath, "-falloff-radius", "-2", "-o", outA},
		{"wave", gridPath, "-steepness", "1.5", "-o", outA},
		{"wave", gridPath, "-origin", "1,2", "-o", outA},
		{"wave", gridPath, "-dir", "north", "-o", outA},
		{"wave", gridPath, "-hard-angle", "200", "-o", outA},
		{"wave", gridPath, "-o", filepath.Join(dir, "bad.txt")},
	}
	for _, tc := range badCases {
		code, _, _ := clitest1.RunCapture(t, tc...)
		if code != clicore.ExitUsage {
			t.Fatalf("args %v: expected ExitUsage (%d), got %d", tc, clicore.ExitUsage, code)
		}
	}
}
