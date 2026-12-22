package clitests2

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"strings"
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

// TestBendCLICurveAxisPivot covers the flags taken over from meshbend, meshtaper and meshtwist: -curve, -bend-axis and -pivot.
func TestBendCLICurveAxisPivot(t *testing.T) {
	dir := t.TempDir()
	pillarPath := filepath.Join(dir, "pillar.glb")
	clitest2.WriteTransformedTestGLB(t, pillarPath, "pillar", clitest1.MakeCLIDeformBeam(0.5, 2.0, 16), math3d.TransformIdentity())
	out := filepath.Join(dir, "out.glb")

	run := func(args ...string) cliassemble2.BendResult {
		t.Helper()
		code, stdout, stderr := clitest1.RunCapture(t, append([]string{"bend", pillarPath, "-o", out, "-json"}, args...)...)
		if code != clicore.ExitOK {
			t.Fatalf("bend %v: exit %d, stderr=%s", args, code, stderr)
		}
		var res cliassemble2.BendResult
		clitest1.DecodeOne(t, stdout, &res)
		return res
	}

	// Defaults keep the report free of the new fields.
	code, stdout, _ := clitest1.RunCapture(t, "bend", pillarPath, "-o", out, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("bend defaults: exit %d", code)
	}
	for _, key := range []string{`"curve"`, `"bendAxis"`, `"pivot"`} {
		if strings.Contains(stdout, key) {
			t.Fatalf("default report holds %s: %s", key, stdout)
		}
	}

	// A bulge taper flares the middle and leaves both ends at their width.
	res := run("-mode", "taper", "-factor", "1", "-curve", "bulge")
	if res.Curve != "bulge" {
		t.Fatalf("curve not reported: %+v", res.BendReport)
	}
	if !nearly(res.BoundsAfter.Size[0], 1.0) || !nearly(res.BoundsAfter.Size[1], res.BoundsBefore.Size[1]) {
		t.Fatalf("bulge taper bounds: before %+v after %+v", res.BoundsBefore, res.BoundsAfter)
	}

	// Bending toward z leaves x alone and swings the top toward +z.
	res = run("-mode", "bend", "-angle", "90", "-bend-axis", "z")
	if res.BendAxis != "z" || !nearly(res.BoundsAfter.Size[0], res.BoundsBefore.Size[0]) || res.BoundsAfter.Max[2] < 1 {
		t.Fatalf("bend toward z: %+v", res.BendReport)
	}

	// The pillar is centred on the world origin, so twisting around the origin matches twisting around its centre.
	centre := run("-mode", "twist", "-angle", "180", "-curve", "smooth")
	res = run("-mode", "twist", "-angle", "180", "-pivot", "origin", "-curve", "smooth")
	if res.Pivot != "origin" || res.Curve != "smooth" || res.BoundsAfter != centre.BoundsAfter || res.VerticesMoved != centre.VerticesMoved {
		t.Fatalf("twist around the origin %+v, around the centre %+v", res.BendReport, centre.BendReport)
	}

	for _, tc := range [][]string{
		{"-mode", "bend", "-curve", "smooth"},
		{"-mode", "stretch", "-curve", "quadratic"},
		{"-curve", "ease-in", "-mode", "twist"},
		{"-mode", "twist", "-bend-axis", "z"},
		{"-mode", "bend", "-axis", "y", "-bend-axis", "y"},
		{"-bend-axis", "w"},
		{"-pivot", "corner"},
	} {
		if code, _, _ := clitest1.RunCapture(t, append([]string{"bend", pillarPath, "-o", out}, tc...)...); code != clicore.ExitUsage {
			t.Errorf("bend %v: exit %d, want %d", tc, code, clicore.ExitUsage)
		}
	}
}

func nearly(a, b float64) bool { return math.Abs(a-b) < 1e-4 }

// TestBendCLIShear covers -mode shear, taken over from meshshear: each vertex of a 2 m pillar slides along -shear-axis by -factor times its height above the -pivot plane, clamped to -limits.
func TestBendCLIShear(t *testing.T) {
	dir := t.TempDir()
	pillarPath := filepath.Join(dir, "pillar.glb")
	clitest2.WriteTransformedTestGLB(t, pillarPath, "pillar", clitest1.MakeCLIDeformBeam(0.5, 2.0, 16), math3d.TransformIdentity())
	out := filepath.Join(dir, "out.glb")

	run := func(args ...string) cliassemble2.BendResult {
		t.Helper()
		code, stdout, stderr := clitest1.RunCapture(t, append([]string{"bend", pillarPath, "-mode", "shear", "-o", out, "-json"}, args...)...)
		if code != clicore.ExitOK {
			t.Fatalf("bend -mode shear %v: exit %d, stderr=%s", args, code, stderr)
		}
		var res cliassemble2.BendResult
		clitest1.DecodeOne(t, stdout, &res)
		return res
	}

	// From the base, a slope of 0.5 slides the top 1 m along x.
	res := run("-factor", "0.5", "-pivot", "min")
	if res.Mode != "shear" || res.Pivot != "min" || !nearly(res.BoundsAfter.Min[0], -0.25) || !nearly(res.BoundsAfter.Max[0], 1.25) || !nearly(res.BoundsAfter.Size[1], 2) {
		t.Fatalf("shear from the base: %+v", res.BendReport)
	}
	if !nearly(res.AngleDeg, math.Atan(0.5)*180/math.Pi) {
		t.Fatalf("shear reports angle %v, want the slope's", res.AngleDeg)
	}

	// Around the middle of the limits, the default pivot, the base and the top slide half as far each way.
	res = run("-factor", "0.5")
	if !nearly(res.BoundsAfter.Min[0], -0.75) || !nearly(res.BoundsAfter.Max[0], 0.75) {
		t.Fatalf("shear around the centre: %+v", res.BendReport)
	}

	// -angle 45 is a slope of 1, toward z; limits clamp the slide to the middle metre.
	res = run("-angle", "45", "-shear-axis", "z", "-limits", "0.25,0.75", "-pivot", "min")
	if res.ShearAxis != "z" || !nearly(res.Factor, 1) || !nearly(res.BoundsAfter.Size[0], 0.5) || !nearly(res.BoundsAfter.Min[2], -0.25) || !nearly(res.BoundsAfter.Max[2], 1.25) {
		t.Fatalf("shear toward z within limits: %+v", res.BendReport)
	}

	// Around the world origin, here the base, matches -pivot min.
	origin := run("-factor", "0.5", "-pivot", "origin")
	if origin.BoundsAfter != run("-factor", "0.5", "-pivot", "min").BoundsAfter {
		t.Fatalf("shear around the origin of a pillar standing on it differs from shear from its base")
	}

	for _, tc := range [][]string{
		{"-mode", "bend", "-pivot", "min"},
		{"-mode", "twist", "-shear-axis", "z"},
		{"-mode", "shear", "-axis", "y", "-shear-axis", "y"},
		{"-mode", "shear", "-angle", "85"},
		{"-mode", "shear", "-shear-axis", "w"},
	} {
		if code, _, _ := clitest1.RunCapture(t, append([]string{"bend", pillarPath, "-o", out}, tc...)...); code != clicore.ExitUsage {
			t.Errorf("bend %v: exit %d, want %d", tc, code, clicore.ExitUsage)
		}
	}
}
