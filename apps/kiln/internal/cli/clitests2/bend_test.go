package clitests2

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

func TestBendCLI(t *testing.T) {
	dir := t.TempDir()
	pillarPath := filepath.Join(dir, "pillar.glb")
	clitest2.WriteTransformedTestGLB(t, pillarPath, "pillar", clitest1.MakeCLIDeformBeam(0.5, 2.0, 16), math3d.TransformIdentity())

	// 1. Bend mode + JSON report + byte determinism.
	outA := filepath.Join(dir, "bend-a.glb")
	outB := filepath.Join(dir, "bend-b.glb")
	code, stA, stderr := clitest1.RunCapture(t, "bend", pillarPath, "-mode", "bend", "-axis", "y", "-angle", "90", "-o", outA, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("bend A: exit %d, stderr=%s", code, stderr)
	}
	var resA cliassemble2.BendResult
	clitest1.DecodeOne(t, stA, &resA)
	if !resA.OK || resA.Command != "bend" || resA.Mode != "bend" || resA.Axis != "y" {
		t.Fatalf("unexpected bend result: %+v", resA)
	}
	if resA.AngleDeg != 90 || resA.LimitMin != 0 || resA.LimitMax != 1 {
		t.Fatalf("unexpected bend params: %+v", resA.BendReport)
	}
	if resA.VerticesTotal == 0 || resA.VerticesMoved == 0 || resA.Bytes == 0 {
		t.Fatalf("expected deformed vertices and non-zero GLB bytes, got %+v", resA)
	}
	if resA.BoundsAfter.Max[1] >= resA.BoundsBefore.Max[1] {
		t.Fatalf("expected maxY to shrink after 90deg bend: before=%.4f after=%.4f", resA.BoundsBefore.Max[1], resA.BoundsAfter.Max[1])
	}

	code, _, stderr = clitest1.RunCapture(t, "bend", pillarPath, "-mode", "bend", "-axis", "y", "-angle", "90", "-o", outB, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("bend B: exit %d, stderr=%s", code, stderr)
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
		t.Fatalf("bend GLB output not deterministic")
	}

	// 2. Twist mode with limits.
	outTwist := filepath.Join(dir, "twist.glb")
	code, stTwist, stderr := clitest1.RunCapture(t, "bend", pillarPath, "-mode", "twist", "-axis", "y", "-angle", "90", "-limits", "0.5,1.0", "-o", outTwist, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("bend twist: exit %d, stderr=%s", code, stderr)
	}
	var resTwist cliassemble2.BendResult
	clitest1.DecodeOne(t, stTwist, &resTwist)
	if !resTwist.OK || resTwist.Mode != "twist" || resTwist.LimitMin != 0.5 || resTwist.LimitMax != 1.0 {
		t.Fatalf("unexpected twist result: %+v", resTwist)
	}
	if resTwist.VerticesMoved == 0 || resTwist.VerticesMoved >= resTwist.VerticesTotal {
		t.Fatalf("expected partial movement under limits 0.5,1.0, got %d/%d", resTwist.VerticesMoved, resTwist.VerticesTotal)
	}

	// 3. Taper mode with negative factor and -lock-x.
	outTaper := filepath.Join(dir, "taper.glb")
	code, stTaper, stderr := clitest1.RunCapture(t, "bend", pillarPath, "-mode", "taper", "-axis", "y", "-factor", "-0.5", "-lock-x", "-o", outTaper, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("bend taper: exit %d, stderr=%s", code, stderr)
	}
	var resTaper cliassemble2.BendResult
	clitest1.DecodeOne(t, stTaper, &resTaper)
	if !resTaper.OK || resTaper.Mode != "taper" || math.Abs(resTaper.Factor+0.5) > 1e-9 {
		t.Fatalf("unexpected taper result: %+v", resTaper)
	}

	// 4. Stretch mode + text summary output.
	outStretch := filepath.Join(dir, "stretch.glb")
	code, stStretch, stderr := clitest1.RunCapture(t, "bend", pillarPath, "-mode", "stretch", "-axis", "y", "-factor", "0.5", "-o", outStretch)
	if code != clicore.ExitOK {
		t.Fatalf("bend stretch: exit %d, stderr=%s", code, stderr)
	}
	if stStretch == "" {
		t.Fatalf("expected text summary on stdout")
	}
	reloaded, ds, err := climesh.LoadMeshInput(outStretch)
	if err != nil || len(ds) > 0 || reloaded == nil || reloaded.Built == nil {
		t.Fatalf("reload stretched GLB failed: err=%v ds=%v", err, ds)
	}

	// 5. Usage errors.
	badCases := [][]string{
		{"bend"},
		{"bend", pillarPath, pillarPath},
		{"bend", pillarPath, "-mode", "skew", "-o", outA},
		{"bend", pillarPath, "-axis", "diagonal", "-o", outA},
		{"bend", pillarPath, "-limits", "0.8,0.2", "-o", outA},
		{"bend", pillarPath, "-limits", "0.5", "-o", outA},
		{"bend", pillarPath, "-limits", "-0.1,1.0", "-o", outA},
		{"bend", pillarPath, "-hard-angle", "200", "-o", outA},
		{"bend", pillarPath, "-o", filepath.Join(dir, "bad.txt")},
	}
	for _, tc := range badCases {
		code, _, _ := clitest1.RunCapture(t, tc...)
		if code != clicore.ExitUsage {
			t.Fatalf("args %v: expected ExitUsage (%d), got %d", tc, clicore.ExitUsage, code)
		}
	}
}
