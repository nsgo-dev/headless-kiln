package clitests5

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediacore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneparams"
)

func hasFieldCode(ds []diag.Diagnostic, code, field string) bool {
	for _, d := range ds {
		if d.Code == code && (field == "" || d.Field == field) {
			return true
		}
	}
	return false
}

func TestFitConverges(t *testing.T) {
	sculpt, ref := clitest4.FitFixture(t)
	out := filepath.Join(t.TempDir(), "ball.fit.sculpt.yaml")
	args := []string{sculpt, "-ref", ref, "-vary", "primitives[0].pos:0.2", "-vary", "primitives[0].radius:0.1", "-o", out}
	code, doc, stdout, stderr := clitest3.RunFit(t, args...)
	if code != clicore.ExitOK || !doc.OK {
		t.Fatalf("exit %d: %s\n%s", code, stderr, stdout)
	}
	// stdout holds only the JSON document, which runFit decoded; progress goes to stderr, one line per sweep.
	lines := strings.Split(strings.TrimSuffix(stderr, "\n"), "\n")
	if len(lines) < 2 {
		t.Errorf("progress lines: %q", stderr)
	}
	for i, l := range lines {
		if want := "kiln fit: sweep " + strconv.Itoa(i+1) + "  evals "; !strings.HasPrefix(l, want) || !strings.Contains(l, "/400  cost ") || !strings.Contains(l, "  iou ") || !strings.HasSuffix(l, " m") {
			t.Errorf("progress line %d: %q", i+1, l)
		}
	}
	if !doc.Converged || doc.StopReason != "converged" || doc.Evals < 2 || doc.Evals > clibakemaps.FitDefaultEvals+1 || doc.Size != 128 {
		t.Errorf("search: converged %v %q after %d evals, size %d", doc.Converged, doc.StopReason, doc.Evals, doc.Size)
	}
	// Within one pixel's world size of the sphere the references were drawn from.
	const px = 0.03
	for path, want := range map[string]float64{"primitives[0].pos[0]": 0.1, "primitives[0].pos[1]": 0, "primitives[0].pos[2]": 0, "primitives[0].radius": 0.3} {
		p := clitest1.FitParamByPath(t, doc, path)
		if math.Abs(p.After-want) > px {
			t.Errorf("%s fitted to %v, want %v within %v", path, p.After, want, px)
		}
		if p.Line != 5 || p.Unit != "m" || p.Unobserved {
			t.Errorf("%s: %+v", path, p)
		}
	}
	if len(doc.Views) != 2 || doc.Views[0].View != "front" || doc.Views[1].View != "top" {
		t.Fatalf("views %+v", doc.Views)
	}
	for _, v := range doc.Views {
		if v.Width != 32 || v.Height != 32 || v.MetresPerPixel != 0.03 || v.IoUAfter < 0.9 || v.IoUAfter <= v.IoUBefore || v.CostAfter >= v.CostBefore {
			t.Errorf("view %+v", v)
		}
	}
	if doc.CostAfter >= doc.CostBefore || doc.Output != out {
		t.Errorf("cost %v -> %v, output %q", doc.CostBefore, doc.CostAfter, doc.Output)
	}
	// The output differs from the input only in the fitted numbers, which read back as reported, and kiln compare measures the IoU fit reported.
	written, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(written), "# A ball to fit.\nversion: 1\nresolution: 48\nprimitives:\n  - {shape: sphere, pos: [") || !strings.HasSuffix(string(written), "}   # the ball\n") {
		t.Errorf("output:\n%s", written)
	}
	parsed, ds := sceneparams.ParseSculpt(out, written)
	if parsed == nil || len(ds) > 0 {
		t.Fatal(ds)
	}
	if got := parsed.Primitives[0]; got.Radius != clitest1.FitParamByPath(t, doc, "primitives[0].radius").After || got.Pos[0] != clitest1.FitParamByPath(t, doc, "primitives[0].pos[0]").After {
		t.Errorf("written %+v", got)
	}
	code, cmp, stderr := clitest3.RunCompare(t, out, ref, "-o", filepath.Join(t.TempDir(), "cmp.png"))
	if code != clicore.ExitOK || cmp.Views[0].IoU != doc.Views[0].IoUAfter || cmp.Views[1].IoU != doc.Views[1].IoUAfter {
		t.Errorf("compare: exit %d %s, iou %v and %v, fit reported %+v", code, stderr, cmp.Views[0].IoU, cmp.Views[1].IoU, doc.Views)
	}

	if doc.EvalsPerSecond <= 0 {
		t.Errorf("%v evaluations per second", doc.EvalsPerSecond)
	}
	// A second run, on one core where the first traced each silhouette on every core, gives the same report, apart from its time, and the same file.
	procs := runtime.GOMAXPROCS(1)
	_, doc2, _, _ := clitest3.RunFit(t, args...)
	runtime.GOMAXPROCS(procs)
	doc.MS, doc2.MS, doc.EvalsPerSecond, doc2.EvalsPerSecond = 0, 0, 0, 0
	a, _ := json.Marshal(doc)
	b, _ := json.Marshal(doc2)
	if !bytes.Equal(a, b) {
		t.Errorf("two runs differ:\n%s\n%s", a, b)
	}
	if again, _ := os.ReadFile(out); !bytes.Equal(again, written) {
		t.Error("two runs wrote different files")
	}

	// The text form names the output, each view's IoU and every changed number.
	code, text, _ := clitest1.RunApp(t, nil, "fit", sculpt, "-ref", ref, "-vary", "primitives[0].radius:0.1", "-o", out)
	if code != clicore.ExitOK || !strings.HasPrefix(text, out+"\nfront iou ") || !strings.Contains(text, "primitives[0].radius: 0.25 -> ") {
		t.Errorf("text output: exit %d %q", code, text)
	}
}

func TestFitWarnings(t *testing.T) {
	sculpt, ref := clitest4.FitFixture(t, "front")
	out := filepath.Join(t.TempDir(), "o.sculpt.yaml")
	// The front view cannot see z, and a radius may change by only 0.02 of the 0.05 it needs.
	code, doc, _, stderr := clitest3.RunFit(t, sculpt, "-ref", ref, "-vary", "primitives[0].pos:0.2", "-vary", "primitives[0].radius:0.02", "-o", out)
	if code != clicore.ExitOK {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if p := clitest1.FitParamByPath(t, doc, "primitives[0].pos[2]"); !p.Unobserved || p.After != 0 {
		t.Errorf("depth along the only view: %+v", p)
	}
	if p := clitest1.FitParamByPath(t, doc, "primitives[0].radius"); !p.AtBound || p.After != 0.27 || p.Hi != 0.27 {
		t.Errorf("radius: %+v", p)
	}
	if !hasFieldCode(doc.Diagnostics, diag.CodeFitParamUnobserved, "primitives[0].pos[2]") || !hasFieldCode(doc.Diagnostics, diag.CodeFitParamAtBound, "primitives[0].radius") {
		t.Errorf("diagnostics %+v", doc.Diagnostics)
	}
	for _, d := range doc.Diagnostics {
		if d.Severity != diag.Warning || d.Line != 5 || d.File != sculpt {
			t.Errorf("diagnostic %+v", d)
		}
	}

	// A budget of three evaluations stops the search before it converges.
	_, doc, _, _ = clitest3.RunFit(t, sculpt, "-ref", ref, "-vary", "primitives[0].radius:0.1", "-max-evals", "3", "-o", out)
	if doc.Converged || doc.StopReason != "budget" || doc.Evals != 4 {
		t.Errorf("budget: converged %v %q after %d evals", doc.Converged, doc.StopReason, doc.Evals)
	}

	// A sculpt already at the reference cannot improve.
	exact := clitest1.WriteTestFile(t, filepath.Join(filepath.Dir(sculpt), "exact.sculpt.yaml"), "version: 1\nresolution: 48\nprimitives:\n  - {shape: sphere, pos: [0.1, 0, 0], radius: 0.3}\n")
	_, doc, _, _ = clitest3.RunFit(t, exact, "-ref", ref, "-vary", "primitives[0].pos[2]:0.1", "-o", out)
	if !hasFieldCode(doc.Diagnostics, diag.CodeFitNoImprovement, "") {
		t.Errorf("no improvement: %+v", doc.Diagnostics)
	}

	// A number the search never moves keeps its exact value and text, however many decimals it has, and a fit that improves nothing writes the input unchanged.
	const long = "version: 1\nresolution: 48\nprimitives:\n  - {shape: sphere, pos: [0.1000003, 0, 0.0333333], radius: 0.3}\n"
	longPath := clitest1.WriteTestFile(t, filepath.Join(filepath.Dir(sculpt), "long.sculpt.yaml"), long)
	_, doc, _, _ = clitest3.RunFit(t, longPath, "-ref", ref, "-vary", "primitives[0].pos[2]:0.2", "-o", out)
	if p := clitest1.FitParamByPath(t, doc, "primitives[0].pos[2]"); !p.Unobserved || p.Before != 0.0333333 || p.After != 0.0333333 || p.Delta != 0 {
		t.Errorf("unmoved number: %+v", p)
	}
	if written, _ := os.ReadFile(out); string(written) != long {
		t.Errorf("unmoved numbers rewritten:\n%s", written)
	}
}

func TestFitUsage(t *testing.T) {
	sculpt, ref := clitest4.FitFixture(t, "front")
	dir := filepath.Dir(sculpt)
	snapped := clitest1.WriteTestFile(t, filepath.Join(dir, "snap.sculpt.yaml"), "version: 1\nprimitives:\n  - {shape: sphere, radius: 0.3}\n  - {shape: sphere, pos: [0.3, 0, 0], radius: 0.1, snap: {gap: 0}}\n")
	var many strings.Builder
	many.WriteString("version: 1\nprimitives:\n")
	for range 22 {
		many.WriteString("  - {shape: sphere, pos: [0, 0, 0], radius: 0.1}\n")
	}
	big := clitest1.WriteTestFile(t, filepath.Join(dir, "many.sculpt.yaml"), many.String())
	for _, c := range []struct {
		name string
		args []string
		want string
	}{
		{"no vary", []string{sculpt, "-ref", ref}, "-vary or -auto is required"},
		{"no ref", []string{sculpt, "-vary", "primitives[0].radius:0.1"}, "-ref is required"},
		{"not a sculpt", []string{ref, "-ref", ref, "-vary", "primitives[0].radius:0.1"}, "not a sculpt file"},
		{"unfittable", []string{sculpt, "-ref", ref, "-vary", "primitives[0].color:0.1"}, "cannot be fitted"},
		{"out of range", []string{sculpt, "-ref", ref, "-vary", "primitives[3].radius:0.1"}, "out of range"},
		{"zero delta", []string{sculpt, "-ref", ref, "-vary", "primitives[0].radius:0"}, "must be a positive number"},
		{"no delta", []string{sculpt, "-ref", ref, "-vary", "primitives[0].radius"}, "not PATH:DELTA"},
		{"twice", []string{sculpt, "-ref", ref, "-vary", "primitives[0].pos:0.1", "-vary", "primitives[0].pos[1]:0.1"}, "listed twice"},
		{"snapped", []string{snapped, "-ref", ref, "-vary", "primitives[1].pos:0.1"}, "snap"},
		{"too many", []string{big, "-ref", ref, "-vary", "primitives[*].pos:0.1"}, "more than 64"},
		{"size", []string{sculpt, "-ref", ref, "-vary", "primitives[0].radius:0.1", "-size", "16"}, "-size must be between"},
		{"evals", []string{sculpt, "-ref", ref, "-vary", "primitives[0].radius:0.1", "-max-evals", "0"}, "-max-evals must be between"},
		{"output", []string{sculpt, "-ref", ref, "-vary", "primitives[0].radius:0.1", "-o", filepath.Join(dir, "o.yaml")}, "must end in .sculpt.yaml"},
	} {
		code, doc, _, stderr := clitest3.RunFit(t, c.args...)
		if code != clicore.ExitUsage || doc.OK || !strings.Contains(stderr, c.want) {
			t.Errorf("%s: exit %d ok %v, stderr %q, want exit 2 mentioning %q", c.name, code, doc.OK, stderr, c.want)
		}
	}
	// An iso view is refused where the reference file says it, like kiln compare refuses it.
	iso := clitest1.WriteTestFile(t, filepath.Join(dir, "iso.reference.yaml"), "version: 1\nviews:\n  - view: iso\n    image: front.png\n    metresPerPixel: 0.03\n    anchor: {pixel: [16, 16]}\n")
	code, doc, _, _ := clitest3.RunFit(t, sculpt, "-ref", iso, "-vary", "primitives[0].radius:0.1")
	if code != clicore.ExitFailed || !hasFieldCode(doc.Diagnostics, diag.CodeReferenceInvalid, "views[0].view") {
		t.Errorf("iso: exit %d %+v", code, doc.Diagnostics)
	}
}

func TestFitCost(t *testing.T) {
	// A 4x1 reference covering pixels 0 and 1; the model covers 1 and 3. Pixel 3 lies 2 px from the reference, and the missed pixel 0 lies 1 px from the model.
	ref := mediacore.Mask{W: 4, H: 1, Bits: []bool{true, true, false, false}}
	tg := clibakemaps.FitTarget{W: 4, H: 1, Ref: ref, RefDT: mediacore.MaskEDT(ref.Bits, 4, 1), Area: 2}
	if got := clibakemaps.FitCost([]bool{false, true, false, true}, tg); got != (2.0+1.0)/2 {
		t.Errorf("cost %v, want 1.5", got)
	}
	if got := clibakemaps.FitCost([]bool{true, true, false, false}, tg); got != 0 {
		t.Errorf("cost of the reference itself %v", got)
	}
	// With no model pixel every reference pixel counts as w+h away.
	if got := clibakemaps.FitCost([]bool{false, false, false, false}, tg); got != 5 {
		t.Errorf("cost of an empty model %v, want 5", got)
	}
}

func TestRoundFit(t *testing.T) {
	for v, want := range map[float64]float64{0.123456: 0.1235, -0.00004: 0, -2.5: -2.5, 0.30004999: 0.3} {
		if got := clibakemaps.RoundFit(v); got != want {
			t.Errorf("roundFit(%v) = %v, want %v", v, got, want)
		}
	}
}
