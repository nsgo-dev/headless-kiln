package cli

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

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media/mediacore"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/sceneparams"
)

// fitFixture writes 32x32 front and top references of a sphere of radius 0.3 at x = 0.1, 0.03 m per pixel, and a sculpt of a sphere of radius 0.25 at the origin, and returns the sculpt and reference paths.
func fitFixture(t *testing.T, views ...string) (sculpt, ref string) {
	t.Helper()
	dir := t.TempDir()
	if len(views) == 0 {
		views = []string{"front", "top"}
	}
	var b strings.Builder
	b.WriteString("version: 1\nviews:\n")
	for _, v := range views {
		// The disc is symmetric about the image's horizontal axis, so the same image serves the front view (x right, y up) and the top view (x right, -z up).
		writeDiscReference(t, dir, v+".png", 32, 32, 16, 16, 0.03, disc{0.1, 0, 0.3})
		b.WriteString("  - view: " + v + "\n    image: " + v + ".png\n    metresPerPixel: 0.03\n    anchor: {pixel: [16, 16]}\n")
	}
	ref = writeTestFile(t, filepath.Join(dir, "ball.reference.yaml"), b.String())
	sculpt = writeTestFile(t, filepath.Join(dir, "ball.sculpt.yaml"), "# A ball to fit.\nversion: 1\nresolution: 48\nprimitives:\n  - {shape: sphere, pos: [0, 0, 0], radius: 0.25}   # the ball\n")
	return sculpt, ref
}

func runFit(t *testing.T, args ...string) (int, fitResult, string, string) {
	t.Helper()
	code, stdout, stderr := runApp(t, nil, append(append([]string{"fit"}, args...), "-json")...)
	var doc fitResult
	decodeOne(t, stdout, &doc)
	return code, doc, stdout, stderr
}

func fitParamByPath(t *testing.T, doc fitResult, path string) fitParam {
	t.Helper()
	for _, p := range doc.Params {
		if p.Path == path {
			return p
		}
	}
	t.Fatalf("no param %s in %+v", path, doc.Params)
	return fitParam{}
}

func hasFieldCode(ds []diag.Diagnostic, code, field string) bool {
	for _, d := range ds {
		if d.Code == code && (field == "" || d.Field == field) {
			return true
		}
	}
	return false
}

func TestFitConverges(t *testing.T) {
	sculpt, ref := fitFixture(t)
	out := filepath.Join(t.TempDir(), "ball.fit.sculpt.yaml")
	args := []string{sculpt, "-ref", ref, "-vary", "primitives[0].pos:0.2", "-vary", "primitives[0].radius:0.1", "-o", out}
	code, doc, stdout, stderr := runFit(t, args...)
	if code != ExitOK || !doc.OK {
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
	if !doc.Converged || doc.StopReason != "converged" || doc.Evals < 2 || doc.Evals > fitDefaultEvals+1 || doc.Size != 128 {
		t.Errorf("search: converged %v %q after %d evals, size %d", doc.Converged, doc.StopReason, doc.Evals, doc.Size)
	}
	// Within one pixel's world size of the sphere the references were drawn from.
	const px = 0.03
	for path, want := range map[string]float64{"primitives[0].pos[0]": 0.1, "primitives[0].pos[1]": 0, "primitives[0].pos[2]": 0, "primitives[0].radius": 0.3} {
		p := fitParamByPath(t, doc, path)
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
	if got := parsed.Primitives[0]; got.Radius != fitParamByPath(t, doc, "primitives[0].radius").After || got.Pos[0] != fitParamByPath(t, doc, "primitives[0].pos[0]").After {
		t.Errorf("written %+v", got)
	}
	code, cmp, stderr := runCompare(t, out, ref, "-o", filepath.Join(t.TempDir(), "cmp.png"))
	if code != ExitOK || cmp.Views[0].IoU != doc.Views[0].IoUAfter || cmp.Views[1].IoU != doc.Views[1].IoUAfter {
		t.Errorf("compare: exit %d %s, iou %v and %v, fit reported %+v", code, stderr, cmp.Views[0].IoU, cmp.Views[1].IoU, doc.Views)
	}

	if doc.EvalsPerSecond <= 0 {
		t.Errorf("%v evaluations per second", doc.EvalsPerSecond)
	}
	// A second run, on one core where the first traced each silhouette on every core, gives the same report, apart from its time, and the same file.
	procs := runtime.GOMAXPROCS(1)
	_, doc2, _, _ := runFit(t, args...)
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
	code, text, _ := runApp(t, nil, "fit", sculpt, "-ref", ref, "-vary", "primitives[0].radius:0.1", "-o", out)
	if code != ExitOK || !strings.HasPrefix(text, out+"\nfront iou ") || !strings.Contains(text, "primitives[0].radius: 0.25 -> ") {
		t.Errorf("text output: exit %d %q", code, text)
	}
}

func TestFitWarnings(t *testing.T) {
	sculpt, ref := fitFixture(t, "front")
	out := filepath.Join(t.TempDir(), "o.sculpt.yaml")
	// The front view cannot see z, and a radius may change by only 0.02 of the 0.05 it needs.
	code, doc, _, stderr := runFit(t, sculpt, "-ref", ref, "-vary", "primitives[0].pos:0.2", "-vary", "primitives[0].radius:0.02", "-o", out)
	if code != ExitOK {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if p := fitParamByPath(t, doc, "primitives[0].pos[2]"); !p.Unobserved || p.After != 0 {
		t.Errorf("depth along the only view: %+v", p)
	}
	if p := fitParamByPath(t, doc, "primitives[0].radius"); !p.AtBound || p.After != 0.27 || p.Hi != 0.27 {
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
	_, doc, _, _ = runFit(t, sculpt, "-ref", ref, "-vary", "primitives[0].radius:0.1", "-max-evals", "3", "-o", out)
	if doc.Converged || doc.StopReason != "budget" || doc.Evals != 4 {
		t.Errorf("budget: converged %v %q after %d evals", doc.Converged, doc.StopReason, doc.Evals)
	}

	// A sculpt already at the reference cannot improve.
	exact := writeTestFile(t, filepath.Join(filepath.Dir(sculpt), "exact.sculpt.yaml"), "version: 1\nresolution: 48\nprimitives:\n  - {shape: sphere, pos: [0.1, 0, 0], radius: 0.3}\n")
	_, doc, _, _ = runFit(t, exact, "-ref", ref, "-vary", "primitives[0].pos[2]:0.1", "-o", out)
	if !hasFieldCode(doc.Diagnostics, diag.CodeFitNoImprovement, "") {
		t.Errorf("no improvement: %+v", doc.Diagnostics)
	}

	// A number the search never moves keeps its exact value and text, however many decimals it has, and a fit that improves nothing writes the input unchanged.
	const long = "version: 1\nresolution: 48\nprimitives:\n  - {shape: sphere, pos: [0.1000003, 0, 0.0333333], radius: 0.3}\n"
	longPath := writeTestFile(t, filepath.Join(filepath.Dir(sculpt), "long.sculpt.yaml"), long)
	_, doc, _, _ = runFit(t, longPath, "-ref", ref, "-vary", "primitives[0].pos[2]:0.2", "-o", out)
	if p := fitParamByPath(t, doc, "primitives[0].pos[2]"); !p.Unobserved || p.Before != 0.0333333 || p.After != 0.0333333 || p.Delta != 0 {
		t.Errorf("unmoved number: %+v", p)
	}
	if written, _ := os.ReadFile(out); string(written) != long {
		t.Errorf("unmoved numbers rewritten:\n%s", written)
	}
}

func TestFitUsage(t *testing.T) {
	sculpt, ref := fitFixture(t, "front")
	dir := filepath.Dir(sculpt)
	snapped := writeTestFile(t, filepath.Join(dir, "snap.sculpt.yaml"), "version: 1\nprimitives:\n  - {shape: sphere, radius: 0.3}\n  - {shape: sphere, pos: [0.3, 0, 0], radius: 0.1, snap: {gap: 0}}\n")
	var many strings.Builder
	many.WriteString("version: 1\nprimitives:\n")
	for range 22 {
		many.WriteString("  - {shape: sphere, pos: [0, 0, 0], radius: 0.1}\n")
	}
	big := writeTestFile(t, filepath.Join(dir, "many.sculpt.yaml"), many.String())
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
		code, doc, _, stderr := runFit(t, c.args...)
		if code != ExitUsage || doc.OK || !strings.Contains(stderr, c.want) {
			t.Errorf("%s: exit %d ok %v, stderr %q, want exit 2 mentioning %q", c.name, code, doc.OK, stderr, c.want)
		}
	}
	// An iso view is refused where the reference file says it, like kiln compare refuses it.
	iso := writeTestFile(t, filepath.Join(dir, "iso.reference.yaml"), "version: 1\nviews:\n  - view: iso\n    image: front.png\n    metresPerPixel: 0.03\n    anchor: {pixel: [16, 16]}\n")
	code, doc, _, _ := runFit(t, sculpt, "-ref", iso, "-vary", "primitives[0].radius:0.1")
	if code != ExitFailed || !hasFieldCode(doc.Diagnostics, diag.CodeReferenceInvalid, "views[0].view") {
		t.Errorf("iso: exit %d %+v", code, doc.Diagnostics)
	}
}

func TestFitCost(t *testing.T) {
	// A 4x1 reference covering pixels 0 and 1; the model covers 1 and 3. Pixel 3 lies 2 px from the reference, and the missed pixel 0 lies 1 px from the model.
	ref := mediacore.Mask{W: 4, H: 1, Bits: []bool{true, true, false, false}}
	tg := fitTarget{w: 4, h: 1, ref: ref, refDT: mediacore.MaskEDT(ref.Bits, 4, 1), area: 2}
	if got := fitCost([]bool{false, true, false, true}, tg); got != (2.0+1.0)/2 {
		t.Errorf("cost %v, want 1.5", got)
	}
	if got := fitCost([]bool{true, true, false, false}, tg); got != 0 {
		t.Errorf("cost of the reference itself %v", got)
	}
	// With no model pixel every reference pixel counts as w+h away.
	if got := fitCost([]bool{false, false, false, false}, tg); got != 5 {
		t.Errorf("cost of an empty model %v, want 5", got)
	}
}

func TestRoundFit(t *testing.T) {
	for v, want := range map[float64]float64{0.123456: 0.1235, -0.00004: 0, -2.5: -2.5, 0.30004999: 0.3} {
		if got := roundFit(v); got != want {
			t.Errorf("roundFit(%v) = %v, want %v", v, got, want)
		}
	}
}
