package clitests8

import (
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
)

// teeCAD is a 40 mm T, its bar 10 mm thick on a 10 mm stem, with a 1 mm hole across one arm.
const teeCAD = `version: 1
name: tee
units: mm
parts:
  - name: tee
    primitive: box
    size: [10, 30, 10]
    align:
      y: {anchor: min, to: 0}
    ops:
      - op: union
        part:
          primitive: box
          size: [40, 10, 10]
          move: [0, 18, 0]
      - op: subtract
        part:
          primitive: cylinder
          radius: 0.5
          height: 12
          segments: 16
          rot: [90, 0, 0]
          move: [12, 18, 0]
`

func TestCheckPrintTeeOnPartLine(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tee.cad.yaml")
	clitest2.WriteFile(t, path, teeCAD)
	code, stdout, _ := clitest1.RunCapture(t, "check", path, "-print", "fdm")
	if code != clicore.ExitFailed {
		t.Fatalf("check -print fdm: exit %d, want 1\n%s", code, stdout)
	}
	for _, want := range []string{
		path + `:5:5: error print-hole-too-small: "tee" has a hole 0.981 mm across`,
		path + `:5:5: warning print-needs-support: "tee" needs 307.071 mm2 of fdm support printed with +y up, in 3 areas`,
		"fix: print with +z up (-print-up +z), which needs 0 mm2 of support",
	} {
		if !strings.Contains(stdout, want) {
			t.Fatalf("check output lacks %q:\n%s", want, stdout)
		}
	}
	if strings.Contains(stdout, "print-not-watertight") || strings.Contains(stdout, "print-too-large") {
		t.Fatalf("closed T within the build volume reported:\n%s", stdout)
	}
	// SLA keeps a 1 mm hole open; only supports remain, a warning.
	if code, stdout, _ := clitest1.RunCapture(t, "check", path, "-print", "sla"); code != clicore.ExitOK || !strings.Contains(stdout, "print-needs-support") {
		t.Fatalf("check -print sla: exit %d\n%s", code, stdout)
	}
}

func TestInspectPrintTeeAutoOrientation(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "tee.cad.yaml")
	clitest2.WriteFile(t, path, teeCAD)
	heat := filepath.Join(dir, "out", "tee-print.png")
	code, stdout, stderr := clitest1.RunCapture(t, "inspect", path, "-print", "fdm", "-print-up", "auto", "-print-heatmap", heat, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("inspect: exit %d, stderr=%s", code, stderr)
	}
	var doc cliassemble3.InspectResult
	clitest1.DecodeOne(t, stdout, &doc)
	p := doc.Print
	if p == nil || p.Up != "+z" || p.SupportArea != 0 || !p.Fits || p.Rotate == nil || p.Rotate.Degrees != 90 {
		t.Fatalf("print = %+v, want the T laid flat with +z up", p)
	}
	if p.Process.Name != "fdm" || p.Process.MaxOverhang != 45 || len(p.Orientations) != 18 || p.Orientations[0].Up != "+z" {
		t.Fatalf("process %+v, %d orientations", p.Process, len(p.Orientations))
	}
	var upright *climesh.PrintOrientationInfo
	for i := range p.Orientations {
		if p.Orientations[i].Up == "+y" {
			upright = &p.Orientations[i]
		}
	}
	if upright == nil || math.Abs(upright.SupportArea-0.000307071) > 1e-9 {
		t.Fatalf("upright T orientation %+v", upright)
	}
	part := p.Parts[0]
	if !part.Watertight || part.Hole == nil || math.Abs(part.Hole.Size-0.001) > 5e-5 || part.Pin != nil || part.Wall.Samples == 0 {
		t.Fatalf("part = %+v", part)
	}
	f, err := os.Open(heat)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	if b := img.Bounds(); b.Dx() != 960 || b.Dy() != 480 || p.Heatmap != heat {
		t.Fatalf("heatmap %v at %q", b, p.Heatmap)
	}
}

func TestCheckPrintThinTubeAndImportedModel(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sleeve.cad.yaml")
	clitest2.WriteFile(t, path, `version: 1
name: sleeve
units: mm
parts:
  - name: sleeve
    primitive: pipe
    outerRadius: 10
    innerRadius: 9.6
    height: 30
    segments: 64
`)
	code, stdout, _ := clitest1.RunCapture(t, "check", path, "-print", "fdm")
	// A millimetre file's findings are in millimetres.
	if code != clicore.ExitFailed || !strings.Contains(stdout, path+`:5:5: error wall-too-thin: "sleeve" has a wall 0.4`) || !strings.Contains(stdout, "under the fdm minimum wall 0.8 mm (override with -min-wall)") {
		t.Fatalf("check -print fdm: exit %d\n%s", code, stdout)
	}
	// -min-wall overrides the process's 0.8 mm, and the message names it.
	if code, stdout, _ := clitest1.RunCapture(t, "check", path, "-print", "fdm", "-min-wall", "0.0003"); code != clicore.ExitOK {
		t.Fatalf("check -print fdm -min-wall 0.0003: exit %d\n%s", code, stdout)
	}
	_, metres, _ := clitest1.RunCapture(t, "check", path, "-print", "fdm", "-min-wall", "0.0005")
	for _, v := range []string{"0.5mm", "0.05cm", "0.5 mm"} {
		if code, stdout, _ := clitest1.RunCapture(t, "check", path, "-print", "fdm", "-min-wall", v); code != clicore.ExitFailed || !strings.Contains(stdout, "under -min-wall 0.5 mm;") || stdout != metres {
			t.Fatalf("check -print fdm -min-wall %s: exit %d\n%s\nwant the output of -min-wall 0.0005:\n%s", v, code, stdout, metres)
		}
	}
	if code, _, stderr := clitest1.RunCapture(t, "check", path, "-min-wall", "0.5ft"); code != clicore.ExitUsage || !strings.Contains(stderr, "0.5ft") {
		t.Fatalf("check -min-wall 0.5ft: exit %d, stderr=%s", code, stderr)
	}

	stl := filepath.Join(dir, "sleeve.stl")
	if code, _, stderr := clitest1.RunCapture(t, "cad", path, "-o", stl); code != clicore.ExitOK {
		t.Fatalf("cad: exit %d, stderr=%s", code, stderr)
	}
	code, stdout, _ = clitest1.RunCapture(t, "check", stl, "-print", "fdm")
	if code != clicore.ExitFailed || !strings.Contains(stdout, stl+`: error wall-too-thin:`) {
		t.Fatalf("check sleeve.stl -print fdm: exit %d\n%s", code, stdout)
	}
	code, stdout, stderr := clitest1.RunCapture(t, "inspect", stl, "-print", "fdm", "-json")
	if code != clicore.ExitOK {
		t.Fatalf("inspect sleeve.stl: exit %d, stderr=%s", code, stderr)
	}
	var doc cliassemble3.InspectResult
	clitest1.DecodeOne(t, stdout, &doc)
	if doc.Print == nil || len(doc.Print.Parts) != 1 || !doc.Print.Parts[0].Watertight || doc.Print.Parts[0].Wall.Min > 0.00041 {
		t.Fatalf("print = %+v", doc.Print)
	}
}

func TestCheckPrintOversizeSceneAndClearance(t *testing.T) {
	path := filepath.Join(t.TempDir(), "spatial.scene.yaml")
	clitest2.WriteFile(t, path, clitest3.SpatialScene)
	code, stdout, _ := clitest1.RunCapture(t, "check", path, "-print", "sls")
	if code != clicore.ExitFailed {
		t.Fatalf("check -print sls: exit %d\n%s", code, stdout)
	}
	for _, want := range []string{
		path + ": error print-too-large: the model is [3.05, 1, 1] m printed with +y up, larger than the sls build volume [0.165, 0.3, 0.165] m (override with -print-volume)",
		"fix: scale the model by 0.054098 or less, or split it into parts",
		`error parts-intersect: "right" and "bar" intersect`,
	} {
		if !strings.Contains(stdout, want) {
			t.Fatalf("check output lacks %q:\n%s", want, stdout)
		}
	}
	// SLS needs no support.
	if strings.Contains(stdout, "print-needs-support") {
		t.Fatalf("SLS needs support:\n%s", stdout)
	}
	_, stdout, _ = clitest1.RunCapture(t, "check", path, "-print", "sls", "-print-volume", "4,2,2")
	if strings.Contains(stdout, "print-too-large") || !strings.Contains(stdout, "parts-intersect") {
		t.Fatalf("check in a 4 m volume:\n%s", stdout)
	}
}

func TestPrintFlagValidation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tee.cad.yaml")
	clitest2.WriteFile(t, path, teeCAD)
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"-print-up", "auto"}, "-print-up needs -print"},
		{[]string{"-print", "dlp"}, "-print must be fdm, sla or sls"},
		{[]string{"-print", "fdm", "-print-up", "up"}, "-print-up must be auto"},
		{[]string{"-print", "fdm", "-print-overhang", "120"}, "-print-overhang must be between 0 and 90"},
		{[]string{"-print", "fdm", "-print-volume", "0.2,0,0.2"}, "-print-volume must be three positive lengths"},
	} {
		for _, cmd := range []string{"check", "inspect"} {
			code, _, stderr := clitest1.RunCapture(t, append([]string{cmd, path}, tc.args...)...)
			if code != clicore.ExitUsage || !strings.Contains(stderr, tc.want) {
				t.Errorf("%s %v: exit %d, stderr %q, want %q", cmd, tc.args, code, stderr, tc.want)
			}
		}
	}
}
