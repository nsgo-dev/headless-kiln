package clitests11

import (
	"math"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneparams"
)

// TestCompareSuggest checks that kiln compare -suggest derives, from the ball's regions, its position along x (where the reference sits) and its radius, with a DELTA of at least 2 pixels and enough to close the gap, and prints the kiln fit command; and that it is refused for a scene.
func TestCompareSuggest(t *testing.T) {
	sculpt, ref := clitest4.FitFixture(t)
	code, doc, stderr := clitest3.RunCompare(t, sculpt, ref, "-suggest", "-o", filepath.Join(t.TempDir(), "c.png"))
	if code != clicore.ExitOK || doc.Suggest == nil {
		t.Fatalf("exit %d, suggest %v: %s", code, doc.Suggest, stderr)
	}
	deltas := map[string]float64{}
	for _, v := range doc.Suggest.Vary {
		k := strings.LastIndex(v, ":")
		d, err := strconv.ParseFloat(v[k+1:], 64)
		if err != nil {
			t.Fatalf("%q: %v", v, err)
		}
		deltas[v[:k]] = d
	}
	for _, path := range []string{"primitives[0].pos[0]", "primitives[0].radius"} {
		// The ball is 0.1 m off and 0.05 m short; 2 pixels are 0.06 m.
		if d, ok := deltas[path]; !ok || d < 0.06 || d > 0.3 {
			t.Errorf("%s suggested with DELTA %v (present %v), want 0.06 to 0.3: %v", path, d, ok, doc.Suggest.Vary)
		}
	}
	t.Logf("SUG %v", doc.Suggest.Vary)
	if len(doc.Suggest.Skipped) != 0 {
		t.Errorf("skipped %+v", doc.Suggest.Skipped)
	}
	// Without -suggest the report has no suggestion; the text output ends with the kiln fit command.
	if _, plain, _ := clitest3.RunCompare(t, sculpt, ref, "-o", filepath.Join(t.TempDir(), "c.png")); plain.Suggest != nil {
		t.Errorf("suggest without -suggest: %+v", plain.Suggest)
	}
	_, stdout, _ := clitest1.RunApp(t, nil, "compare", sculpt, ref, "-suggest", "-o", filepath.Join(t.TempDir(), "c.png"))
	lines := strings.Split(strings.TrimSpace(stdout), "\n")
	want := "kiln fit " + clibakemaps.ShellQuote(sculpt) + " -ref " + clibakemaps.ShellQuote(ref) + " -vary '" + doc.Suggest.Vary[0] + "'"
	if last := lines[len(lines)-1]; !strings.HasPrefix(last, want) {
		t.Errorf("last line %q, want it to start %q", last, want)
	}
	scenePath := clitest1.WriteTestFile(t, filepath.Join(t.TempDir(), "s.yaml"), "version: 1\nobjects: []\n")
	if code, _, stderr := clitest3.RunCompare(t, scenePath, ref, "-suggest"); code != clicore.ExitUsage || !strings.Contains(stderr, "-suggest") {
		t.Errorf("scene: exit %d %q", code, stderr)
	}
}

// TestCompareSuggestSkips checks that a number kiln fit cannot vary is skipped with kiln fit's reason: the ball's pos, which the file leaves out.
func TestCompareSuggestSkips(t *testing.T) {
	sculpt, ref := clitest4.FitFixture(t)
	bare := clitest1.WriteTestFile(t, filepath.Join(filepath.Dir(sculpt), "bare.sculpt.yaml"), "version: 1\nresolution: 48\nprimitives:\n  - {shape: sphere, radius: 0.25}\n")
	_, doc, stderr := clitest3.RunCompare(t, bare, ref, "-suggest", "-o", filepath.Join(t.TempDir(), "c.png"))
	if doc.Suggest == nil || !slices.ContainsFunc(doc.Suggest.Vary, func(v string) bool { return strings.HasPrefix(v, "primitives[0].radius:") }) {
		t.Fatalf("suggest %+v: %s", doc.Suggest, stderr)
	}
	if len(doc.Suggest.Skipped) == 0 || doc.Suggest.Skipped[0].Path != "primitives[0].pos[0]" || !strings.Contains(doc.Suggest.Skipped[0].Reason, "write") {
		t.Errorf("skipped %+v", doc.Suggest.Skipped)
	}
}

// TestFitAuto checks that kiln fit -auto, with no -vary, fits the ball as closely as the explicit -vary flags do and reports what it varied, and that an explicit -vary keeps its own range.
func TestFitAuto(t *testing.T) {
	sculpt, ref := clitest4.FitFixture(t)
	code, doc, stdout, stderr := clitest3.RunFit(t, sculpt, "-ref", ref, "-auto", "-o", filepath.Join(t.TempDir(), "a.sculpt.yaml"))
	if code != clicore.ExitOK || doc.Auto == nil || len(doc.Auto.Vary) == 0 {
		t.Fatalf("exit %d auto %+v: %s\n%s", code, doc.Auto, stderr, stdout)
	}
	const px = 0.03
	for path, want := range map[string]float64{"primitives[0].pos[0]": 0.1, "primitives[0].radius": 0.3} {
		p := clitest1.FitParamByPath(t, doc, path)
		if math.Abs(p.After-want) > px {
			t.Errorf("%s fitted to %v, want %v within %v", path, p.After, want, px)
		}
	}
	t.Logf("AUTO evals %d %v", doc.Evals, doc.Auto.Vary)
	code, doc, _, stderr = clitest3.RunFit(t, sculpt, "-ref", ref, "-auto", "-vary", "primitives[0].radius:0.01", "-o", filepath.Join(t.TempDir(), "b.sculpt.yaml"))
	if code != clicore.ExitOK {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if p := clitest1.FitParamByPath(t, doc, "primitives[0].radius"); p.Hi != 0.26 {
		t.Errorf("radius searched up to %v, want the -vary range's 0.26", p.Hi)
	}
	for _, v := range doc.Auto.Vary {
		if strings.HasPrefix(v, "primitives[0].radius:") {
			t.Errorf("-auto added %s, which -vary names", v)
		}
	}
}

// TestSuggestLimits checks that -suggest and -auto are refused where no region names a sculpt primitive (a CAD model, a scene, an asset), and that with direct -ref-* images the suggested command repeats them.
func TestSuggestLimits(t *testing.T) {
	sculpt, ref := clitest4.FitFixture(t)
	dir := filepath.Dir(ref)
	for _, args := range [][]string{{"compare", "part.cad.yaml", ref, "-suggest"}, {"compare", "s.scene.yaml", ref, "-suggest"}, {"compare", "m.glb", ref, "-suggest"}, {"fit", "part.cad.yaml", "-ref", ref, "-auto"}} {
		code, _, stderr := clitest1.RunApp(t, nil, append(args, "-json")...)
		if code != clicore.ExitUsage || !strings.Contains(stderr, "sculpt primitives") {
			t.Errorf("%v: exit %d, stderr %q", args, code, stderr)
		}
	}
	front := filepath.Join(dir, "front.png")
	code, stdout, stderr := clitest1.RunApp(t, nil, "compare", sculpt, "-ref-front", front, "-ref-height", "0.6", "-suggest", "-o", filepath.Join(t.TempDir(), "c.png"))
	lines := strings.Split(strings.TrimSpace(stdout), "\n")
	if want := "kiln fit " + clibakemaps.ShellQuote(sculpt) + " -ref-front " + clibakemaps.ShellQuote(front) + " -ref-height 0.6 -vary "; code != clicore.ExitOK || !strings.HasPrefix(lines[len(lines)-1], want) {
		t.Errorf("exit %d, last line %q, want it to start %q: %s", code, lines[len(lines)-1], want, stderr)
	}
}

// TestCompareMirrorPairs checks that a mirrored sculpt's mirror-image regions name the same authored primitive, the one on the reflected side with mirrored set, each part marked with its side of the plane and each region with its partner's id, while a region the reference has on one side only stays unpaired.
func TestCompareMirrorPairs(t *testing.T) {
	dir := t.TempDir()
	// Ears too small and too low on both sides, and a tail on the left only.
	clitest3.WriteDiscReference(t, dir, "front.png", 64, 64, 32, 32, 0.02, clitest1.Disc{X: 0, Y: 0, R: 0.3}, clitest1.Disc{X: 0.36, Y: 0.34, R: 0.13}, clitest1.Disc{X: -0.36, Y: 0.34, R: 0.13}, clitest1.Disc{X: -0.38, Y: -0.3, R: 0.08})
	ref := clitest1.WriteTestFile(t, filepath.Join(dir, "m.reference.yaml"), "version: 1\nviews:\n  - view: front\n    image: front.png\n    metresPerPixel: 0.02\n    anchor: {pixel: [32, 32]}\n")
	sculpt := clitest1.WriteTestFile(t, filepath.Join(dir, "m.sculpt.yaml"), "version: 1\nresolution: 64\nmirror: x\nprimitives:\n  - {name: body, shape: sphere, pos: [0, 0, 0], radius: 0.3}\n  - {name: ear, shape: sphere, pos: [0.3, 0.3, 0], radius: 0.09, k: 0}\n")
	code, doc, stderr := clitest3.RunCompare(t, sculpt, ref, "-suggest", "-o", filepath.Join(dir, "c.png"))
	if code != clicore.ExitOK || len(doc.Views) != 1 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	regs := doc.Views[0].Regions
	byID := map[int]clibakemaps.CompareRegion{}
	for _, r := range regs {
		byID[r.ID] = r
	}
	pairs := 0
	for _, r := range regs {
		if r.Part == nil || (r.Part.Side != "+x" && r.Part.Side != "-x") || (r.Part.Side == "-x") != (r.Part.Point[0] < 0) {
			t.Fatalf("region %d part %+v", r.ID, r.Part)
		}
		if r.Mirror == 0 {
			continue
		}
		m, ok := byID[r.Mirror]
		if !ok || m.Mirror != r.ID || m.Part.Side == r.Part.Side {
			t.Fatalf("region %d pairs with %d: %+v", r.ID, r.Mirror, m)
		}
		pairs++
		a, b := r.Part.Primitives[0], m.Part.Primitives[0]
		if a.Path != "primitives[1]" || a.Path != b.Path || a.Mirrored == b.Mirrored || a.Mirrored != (r.Part.Side == "-x") {
			t.Errorf("region %d names %+v on %s, its mirror %d names %+v on %s", r.ID, a, r.Part.Side, m.ID, b, m.Part.Side)
		}
	}
	if pairs != 4 {
		t.Errorf("%d paired regions, want the ears' two under and two over regions: %+v", pairs, regs)
	}
	for _, r := range regs {
		if r.Mirror == 0 && r.Part.Side != "-x" {
			t.Errorf("unpaired region %d on %s, want only the left tail unpaired", r.ID, r.Part.Side)
		}
	}
}

// TestSuggestNestedPaths checks the numbers -suggest offers for primitives placed by more than pos: a tube's locks by their scalp, lift and lengths rather than its points, and a panel by its pos and the last point of its wrap.
func TestSuggestNestedPaths(t *testing.T) {
	doc, ds := sceneparams.ParseSculpt("t.sculpt.yaml", []byte(`version: 1
primitives:
  - {shape: tube, radius: 0.002, locks: {pos: [0, 0, 0], radii: [0.08, 0.09, 0.085], count: 4, length: [0.1, 0.2]}}
  - {shape: panel, pos: [0, 1, 0], wrap: [[0.1, 0], [0.12, -0.2]], outline: [[-0.1, 0], [0.1, 0], [0, 0.1]]}
`))
	if doc == nil || len(ds) > 0 {
		t.Fatal(ds)
	}
	paths := func(i int) string {
		var out []string
		for _, c := range clibakemaps.SuggestPrimPaths(doc, i, []int{0, 1}, 0.01) {
			out = append(out, c.Path+":"+strconv.FormatFloat(c.Delta, 'g', -1, 64))
		}
		return strings.Join(out, " ")
	}
	if got, want := paths(0), "primitives[0].locks.radii:0.01 primitives[0].locks.lift:0.01 primitives[0].locks.length:0.02"; got != want {
		t.Errorf("locks suggest %q, want %q", got, want)
	}
	if got, want := paths(1), "primitives[1].pos[0]:0.01 primitives[1].pos[1]:0.01 primitives[1].wrap[1]:0.01"; got != want {
		t.Errorf("panel suggest %q, want %q", got, want)
	}
}
