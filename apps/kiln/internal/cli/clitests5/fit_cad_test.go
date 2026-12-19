package clitests5

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcompile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

func TestFitCADParamsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Ground-truth CAD model: width=100mm, height=80mm, depth=60mm, with an expression-derived cap.
	truthYAML := `# Parametric housing
version: 1
name: housing
units: mm
params:
  width: 100   # main width
  height: 80   # main height
  depth: 60
  capW: width * 0.5
parts:
  - name: body
    primitive: box
    size: [width, height, depth]
    move: [0, height / 2, 0]
  - name: cap
    primitive: box
    size: [capW, 20, depth * 0.5]
    move: [0, height + 10, 0]
`
	truthAsm := clitest1.CompileTestCAD(t, "truth.cad.yaml", truthYAML)

	const w, h = 128, 128
	const mpp = 0.0015 // 1.5 mm/px
	frontPNG := filepath.Join(dir, "front.png")
	rightPNG := filepath.Join(dir, "right.png")
	clitest1.WriteCADReferencePNG(t, frontPNG, truthAsm, scenecore4.ViewFront, w, h, mpp, [2]float64{64, 112}, math3d.Vec3{})
	clitest1.WriteCADReferencePNG(t, rightPNG, truthAsm, scenecore4.ViewRight, w, h, mpp, [2]float64{64, 112}, math3d.Vec3{})

	refPath := clitest1.WriteTestFile(t, filepath.Join(dir, "housing.reference.yaml"), `version: 1
views:
  - view: front
    image: front.png
    metresPerPixel: 0.0015
    anchor: {pixel: [64, 112]}
  - view: right
    image: right.png
    metresPerPixel: 0.0015
    anchor: {pixel: [64, 112]}
`)

	// Perturbed CAD model: width=76mm (off by -24mm), height=64mm (off by -16mm), depth=48mm (off by -12mm).
	perturbedYAML := `# Parametric housing
version: 1
name: housing
units: mm
params:
  width: 76   # main width
  height: 64   # main height
  depth: 48
  capW: width * 0.5
parts:
  - name: body
    primitive: box
    size: [width, height, depth]
    move: [0, height / 2, 0]
  - name: cap
    primitive: box
    size: [capW, 20, depth * 0.5]
    move: [0, height + 10, 0]
`
	inPath := clitest1.WriteTestFile(t, filepath.Join(dir, "housing.cad.yaml"), perturbedYAML)

	out1 := filepath.Join(dir, "housing.fit1.cad.yaml")
	code, doc1, stdout, stderr := clitest3.RunFit(t, inPath, "-ref", refPath, "-vary", "params.width:35", "-vary", "height:30", "-vary", "depth:25", "-o", out1)
	if code != clicore.ExitOK || !doc1.OK {
		t.Fatalf("fit cad: exit %d stderr=%s\nstdout=%s", code, stderr, stdout)
	}
	if !doc1.Converged || doc1.StopReason != "converged" {
		t.Errorf("expected convergence, got converged=%v reason=%q evals=%d", doc1.Converged, doc1.StopReason, doc1.Evals)
	}
	if doc1.CostAfter >= doc1.CostBefore {
		t.Errorf("cost did not drop: %v -> %v", doc1.CostBefore, doc1.CostAfter)
	}
	for _, v := range doc1.Views {
		if v.IoUAfter <= v.IoUBefore || v.IoUAfter < 0.94 {
			t.Errorf("view %s: iou %v -> %v, want >= 0.94", v.View, v.IoUBefore, v.IoUAfter)
		}
	}

	// Check fitted parameter accuracy (within ~2 pixels = 3 mm).
	for path, want := range map[string]float64{"params.width": 100, "params.height": 80, "params.depth": 60} {
		p := clitest1.FitParamByPath(t, doc1, path)
		if p.Unit != "mm" {
			t.Errorf("%s unit = %q, want mm", path, p.Unit)
		}
		if math.Abs(p.After-want) > 3.5 {
			t.Errorf("%s fitted to %v, want %v (within 3.5 mm)", path, p.After, want)
		}
	}

	// Verify spliced YAML preserves comments & expressions and compiles cleanly.
	written1, err := os.ReadFile(out1)
	if err != nil {
		t.Fatal(err)
	}
	for _, keep := range []string{"# Parametric housing", "# main width", "# main height", "capW: width * 0.5"} {
		if !strings.Contains(string(written1), keep) {
			t.Errorf("spliced CAD file lost %q:\n%s", keep, written1)
		}
	}
	parsed, ds := cadcore.Parse(out1, written1)
	if len(ds) > 0 {
		t.Fatalf("reparse fitted CAD: %v", ds)
	}
	if _, ds := cadcompile.Compile(parsed); len(ds) > 0 {
		t.Fatalf("recompile fitted CAD: %v", ds)
	}

	if doc1.EvalsPerSecond <= 0 {
		t.Errorf("%v evaluations per second", doc1.EvalsPerSecond)
	}
	// Determinism: a second run, on one core, produces byte-identical output and the same search.
	out2 := filepath.Join(dir, "housing.fit2.cad.yaml")
	procs := runtime.GOMAXPROCS(1)
	code, doc2, _, stderr := clitest3.RunFit(t, inPath, "-ref", refPath, "-vary", "params.width:35", "-vary", "height:30", "-vary", "depth:25", "-o", out2)
	runtime.GOMAXPROCS(procs)
	if doc2.Evals != doc1.Evals || doc2.CostAfter != doc1.CostAfter {
		t.Errorf("one core: %d evaluations to cost %v, every core: %d to %v", doc2.Evals, doc2.CostAfter, doc1.Evals, doc1.CostAfter)
	}
	if code != clicore.ExitOK || !doc2.OK {
		t.Fatalf("second fit cad: exit %d stderr=%s", code, stderr)
	}
	written2, err := os.ReadFile(out2)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(written1, written2) {
		t.Errorf("non-deterministic fit output:\nrun1:\n%s\nrun2:\n%s", written1, written2)
	}

	// Direct -ref-front / -ref-side + -ref-height flags on kiln fit (no *.reference.yaml).
	outDirect := filepath.Join(dir, "housing.direct.cad.yaml")
	code, docD, _, stderr := clitest3.RunFit(t, inPath, "-ref-front", frontPNG, "-ref-side", rightPNG, "-ref-height", "0.10", "-vary", "params.width:35", "-vary", "params.height:30", "-vary", "params.depth:25", "-o", outDirect)
	if code != clicore.ExitOK || !docD.OK {
		t.Fatalf("fit cad direct refs: exit %d stderr=%s", code, stderr)
	}
	if docD.CostAfter >= docD.CostBefore || docD.Views[0].IoUAfter <= docD.Views[0].IoUBefore || docD.Views[0].IoUAfter < 0.94 {
		t.Errorf("direct fit did not improve as expected: cost %v->%v views=%+v", docD.CostBefore, docD.CostAfter, docD.Views)
	}

	// Error cases: expression param, unknown param, duplicate alias, conflicting ref flags.
	for _, tc := range []struct {
		name string
		args []string
		want string
	}{
		{"expression param", []string{inPath, "-ref", refPath, "-vary", "params.capW:10"}, "expression"},
		{"unknown param", []string{inPath, "-ref", refPath, "-vary", "params.nope:10"}, "unknown CAD parameter"},
		{"duplicate param", []string{inPath, "-ref", refPath, "-vary", "width:10", "-vary", "params.width:10"}, "listed twice"},
		{"both ref and direct", []string{inPath, "-ref", refPath, "-ref-front", frontPNG, "-vary", "width:10"}, "not both"},
		{"bad output ext", []string{inPath, "-ref", refPath, "-vary", "width:10", "-o", filepath.Join(dir, "out.yaml")}, "must end in .cad.yaml"},
	} {
		code, doc, _, stderr := clitest3.RunFit(t, tc.args...)
		if code != clicore.ExitUsage || doc.OK || !strings.Contains(stderr, tc.want) {
			t.Errorf("%s: exit %d ok %v stderr=%q, want exit 2 containing %q", tc.name, code, doc.OK, stderr, tc.want)
		}
	}
}
