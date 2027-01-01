package clitests15

import (
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitexpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

const draftSculpt = `version: 1
resolution: 160
primitives:
  - {name: body, shape: sphere, radius: 0.3}
  - {name: orb, shape: sphere, pos: [0, 0.6, 0], radius: 0.08}
  - {name: wire, shape: capsule, a: [0.25, 0, 0], b: [0.45, 0, 0], radius: 0.002}
`

// useBuildCache points the build cache at a fresh directory for the test and returns it.
func useBuildCache(t *testing.T) string {
	t.Helper()
	dir, old := t.TempDir(), clicore.BuildCacheDir
	clicore.BuildCacheDir = func() string { return dir }
	t.Cleanup(func() { clicore.BuildCacheDir = old })
	return dir
}

func runViews(t *testing.T, args ...string) (int, clitexpack.ViewsResult) {
	t.Helper()
	code, stdout, stderr := clitest1.RunCapture(t, append([]string{"views", "-json"}, args...)...)
	var doc clitexpack.ViewsResult
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatalf("%v: %v\n%s\n%s", args, err, stdout, stderr)
	}
	return code, doc
}

func findCode(ds []diag.Diagnostic, code string) *diag.Diagnostic {
	for i := range ds {
		if ds[i].Code == code {
			return &ds[i]
		}
	}
	return nil
}

// TestViewsDraft checks that -draft draws a sculpt whose draft kiln review finds in the build cache and a full build does not, names a stray piece and a part too thin for the grid on their lines, says what it left out, and follows every edit.
func TestViewsDraft(t *testing.T) {
	t.Chdir(t.TempDir())
	useBuildCache(t)
	clitest1.WriteTestFile(t, "a.sculpt.yaml", draftSculpt)
	code, doc := runViews(t, "a.sculpt.yaml", "-draft", "-o", "a.png")
	if code != clicore.ExitOK || !doc.OK || !doc.Draft || !doc.Fast || !strings.Contains(doc.DraftNote, "kiln sculpt") || doc.TileWidth != 480 || doc.TileHeight != 480 || len(doc.Views) != 6 {
		t.Fatalf("exit %d: %+v", code, doc)
	}
	if d := findCode(doc.Diagnostics, diag.CodeSculptFragment); d == nil || d.Severity != diag.Warning || d.Line != 5 {
		t.Errorf("the orb floats 0.22 m over the body, on line 5: %+v", d)
	}
	if d := findCode(doc.Diagnostics, diag.CodeSculptThinFeature); d == nil || d.Line != 6 || !strings.Contains(d.Message, "at resolution 160") {
		t.Errorf("the wire is thinner than the file's own voxels, on line 6: %+v", d)
	}
	for _, c := range []struct {
		args []string
		want string
	}{{[]string{"review", "a.sculpt.yaml", "-size", "40", "-o", "r.png", "-json"}, `"buildCache": "hit"`}, {[]string{"views", "a.sculpt.yaml", "-o", "v.png", "-size", "40", "-fast", "-json"}, `"buildCache": "miss"`}} {
		if _, stdout, _ := clitest1.RunCapture(t, c.args...); !strings.Contains(stdout, c.want) {
			t.Errorf("after the draft, %v does not say %s:\n%s", c.args, c.want, stdout)
		}
	}
	if _, again := runViews(t, "a.sculpt.yaml", "-draft", "-o", "b.png"); again.PixelSHA256 != doc.PixelSHA256 {
		t.Error("the same file drew another picture")
	}
	clitest1.WriteTestFile(t, "a.sculpt.yaml", strings.Replace(draftSculpt, "pos: [0, 0.6, 0], radius: 0.08", "pos: [0, 0.35, 0], radius: 0.09", 1))
	_, edited := runViews(t, "a.sculpt.yaml", "-draft", "-o", "a.png")
	if edited.PixelSHA256 == doc.PixelSHA256 {
		t.Error("an edit left the picture as it was")
	}
	if d := findCode(edited.Diagnostics, diag.CodeSculptFragment); d != nil {
		t.Errorf("the orb sits on the body now: %+v", d)
	}
}

// TestViewsDraftErrors checks that -draft fails a file for what kiln check fails it, and refuses a file it has nothing to build for.
func TestViewsDraftErrors(t *testing.T) {
	t.Chdir(t.TempDir())
	useBuildCache(t)
	for name, text := range map[string]string{
		"key.sculpt.yaml":   "version: 1\nprimitives:\n  - {shape: sphere, radius: 0.3, colour: red}\n",
		"shape.sculpt.yaml": "version: 1\nprimitives:\n  - {name: a, shape: sphere, radius: 0.3}\nshapes:\n  - {name: open, primitives: {b: {move: [0, 1, 0]}}}\n",
		"part.cad.yaml":     "version: 1\nparts:\n  - name: a\n    solid: {box: {size: [1, 1]}}\n",
	} {
		clitest1.WriteTestFile(t, name, text)
		_, stdout, _ := clitest1.RunCapture(t, "check", name, "-json")
		var check clicore.JSONResult
		if err := json.Unmarshal([]byte(stdout), &check); err != nil {
			t.Fatal(err)
		}
		code, doc := runViews(t, name, "-draft", "-o", "x.png")
		if code != clicore.ExitFailed || !diag.HasErrors(doc.Diagnostics) || !reflect.DeepEqual(doc.Diagnostics, check.Diagnostics) {
			t.Errorf("%s: exit %d with %+v, and kiln check says %+v", name, code, doc.Diagnostics, check.Diagnostics)
		}
	}
	clitest1.WriteTestFile(t, "a.sculpt.yaml", draftSculpt)
	if code, _, stderr := clitest1.RunCapture(t, "sculpt", "a.sculpt.yaml", "-resolution", "32", "-o", "a.glb"); code != clicore.ExitOK {
		t.Fatal(stderr)
	}
	for _, args := range [][]string{{"a.glb", "-draft"}, {"a.sculpt.yaml", "-draft", "-camera", "cam"}, {"a.sculpt.yaml", "-draft", "-ref", "r.reference.yaml", "-cols", "2"}} {
		if code, _, _ := clitest1.RunCapture(t, append([]string{"views"}, args...)...); code != clicore.ExitUsage {
			t.Errorf("%v: exit %d, want ExitUsage", args, code)
		}
	}
}

// TestViewsDraftFollowsParts checks that a drafted assembly shows an edit of a part's own file.
func TestViewsDraftFollowsParts(t *testing.T) {
	t.Chdir(t.TempDir())
	useBuildCache(t)
	clitest1.WriteTestFile(t, "ball.sculpt.yaml", "version: 1\nprimitives:\n  - {shape: sphere, radius: 0.3}\n")
	clitest1.WriteTestFile(t, "kit.assembly.yaml", "version: 1\nparts:\n  - {id: ball, sculpt: ball.sculpt.yaml}\n")
	code, a := runViews(t, "kit.assembly.yaml", "-draft", "-size", "96", "-o", "a.png")
	if code != clicore.ExitOK || a.TileWidth != 96 {
		t.Fatalf("exit %d: %+v", code, a)
	}
	clitest1.WriteTestFile(t, "ball.sculpt.yaml", "version: 1\nprimitives:\n  - {shape: box, size: [0.6, 0.2, 0.6]}\n")
	if _, b := runViews(t, "kit.assembly.yaml", "-draft", "-size", "96", "-o", "a.png"); b.PixelSHA256 == a.PixelSHA256 {
		t.Error("an edited part left the assembly's picture as it was")
	}
}

// TestViewsReference checks that -ref puts a row of three tiles per reference view before the views the reference does not show, and reports the overlap and the regions as kiln compare does.
func TestViewsReference(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	useBuildCache(t)
	clitest3.WriteDiscReference(t, dir, "front.png", 200, 120, 100, 60, 0.01, clitest1.Disc{X: -0.4, Y: 0, R: 0.3}, clitest1.Disc{X: 0.45, Y: 0, R: 0.4})
	clitest1.WriteTestFile(t, "pair.reference.yaml", "version: 1\nviews:\n  - view: front\n    image: front.png\n    metresPerPixel: 0.01\n    anchor: {pixel: [100, 60]}\n")
	clitest1.WriteTestFile(t, "pair.sculpt.yaml", "version: 1\nresolution: 64\nsmoothness: 0.01\nprimitives:\n  - {shape: sphere, pos: [-0.4, 0, 0], radius: 0.3}\n  - {shape: sphere, pos: [0.45, 0, 0], radius: 0.3}\n")
	_, cmp, _ := clitest3.RunCompare(t, "pair.sculpt.yaml", "pair.reference.yaml", "-o", "cmp.png")
	code, doc := runViews(t, "pair.sculpt.yaml", "-draft", "-ref", "pair.reference.yaml", "-size", "120", "-o", "v.png")
	if code != clicore.ExitOK || doc.Reference != "pair.reference.yaml" || len(doc.Compare) != 1 {
		t.Fatalf("exit %d: %+v", code, doc)
	}
	if got, want := doc.Compare[0], cmp.Views[0]; got.IoU != want.IoU || len(got.Regions) != len(want.Regions) || got.Regions[0].Part.Primitives[0].Path != "primitives[1]" {
		t.Errorf("views compares as %+v, kiln compare as %+v", got, want)
	}
	if len(doc.Views) != 5 || doc.Views[0].View != "right" {
		t.Errorf("the views after the reference's row are %+v, want the five it does not show", doc.Views)
	}
	f, err := os.Open("v.png")
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := png.DecodeConfig(f)
	// Windows cannot replace a file that is still open, and the next call writes v.png again.
	f.Close()
	if err != nil || cfg.Width != 3*120+2*2 || cfg.Height != 3*120+2*2 {
		t.Errorf("sheet is %dx%d (%v), want three rows of three", cfg.Width, cfg.Height, err)
	}
	_, stdout, _ := clitest1.RunCapture(t, "views", "pair.sculpt.yaml", "-draft", "-ref", "pair.reference.yaml", "-size", "120", "-o", "v.png")
	if !strings.HasPrefix(stdout, "v.png\nsilhouettes: ") || !strings.Contains(stdout, "\nfront iou ") || !strings.Contains(stdout, "\n  1: falls short ") || !strings.Contains(stdout, "at primitives[1], line 6") || !strings.Contains(stdout, "\ndraft: ") {
		t.Errorf("text output: %q", stdout)
	}
	// The colour image takes the place of the image, which may be a bare mask, and one that cannot be used is a warning.
	clitest3.WriteDiscReference(t, dir, "colour.png", 200, 120, 100, 60, 0.01, clitest1.Disc{X: 0, Y: 0, R: 0.1})
	clitest1.WriteTestFile(t, "colour.reference.yaml", "version: 1\nviews:\n  - view: front\n    image: front.png\n    color: colour.png\n    metresPerPixel: 0.01\n    anchor: {pixel: [100, 60]}\n")
	if code, col := runViews(t, "pair.sculpt.yaml", "-draft", "-ref", "colour.reference.yaml", "-size", "120", "-o", "c.png"); code != clicore.ExitOK || col.PixelSHA256 == doc.PixelSHA256 || col.Compare[0].IoU != doc.Compare[0].IoU {
		t.Errorf("with a colour image: exit %d, %+v", code, col)
	}
	clitest1.WriteTestFile(t, "gone.reference.yaml", "version: 1\nviews:\n  - view: front\n    image: front.png\n    color: gone.png\n    metresPerPixel: 0.01\n    anchor: {pixel: [100, 60]}\n")
	code, gone := runViews(t, "pair.sculpt.yaml", "-draft", "-ref", "gone.reference.yaml", "-size", "120", "-o", "g.png")
	if d := findCode(gone.Diagnostics, diag.CodeReferenceInvalid); code != clicore.ExitOK || gone.PixelSHA256 != doc.PixelSHA256 || d == nil || d.Severity != diag.Warning || d.Line != 5 {
		t.Errorf("without its colour image: exit %d, %+v", code, gone.Diagnostics)
	}
	if code, _, stderr := clitest1.RunCapture(t, "views", "pair.sculpt.yaml", "-draft", "-ref", "front.png"); code != clicore.ExitUsage || !strings.Contains(stderr, "kiln reference") {
		t.Errorf("a picture for -ref: exit %d\n%s", code, stderr)
	}
}

// TestBuildFillsTheCache checks that a plain kiln sculpt keeps its .glb for render, views and inspect, that one whose flags change the model does not, and that a build whose file changed under it is not kept.
func TestBuildFillsTheCache(t *testing.T) {
	t.Chdir(t.TempDir())
	useBuildCache(t)
	clitest1.WriteTestFile(t, "a.sculpt.yaml", draftSculpt)
	run := func(args ...string) {
		t.Helper()
		if code, _, stderr := clitest1.RunCapture(t, append([]string{"sculpt", "a.sculpt.yaml"}, args...)...); code != clicore.ExitOK {
			t.Fatalf("%v: exit %d\n%s", args, code, stderr)
		}
	}
	load := func() climesh.BuildCacheUse {
		t.Helper()
		sc, ds, use, err := cliassemble2.LoadModelGLB("a.sculpt.yaml", clicore.ModelVars{})
		if err != nil || sc == nil {
			t.Fatalf("%v %+v", err, ds)
		}
		return use
	}
	cached := func() bool {
		_, _, ok := clicore.OpenBuildCache("a.sculpt.yaml", "sculpt", nil).Lookup()
		return ok
	}
	run("-target-tris", "500", "-o", "a.glb")
	run("-o", "a.obj")
	if cached() {
		t.Fatal("a build with other flags or of another format was kept as the default one")
	}
	run("-o", "a.glb", "-preview", "p.png", "-fast", "-device", "cpu")
	if use := load(); use != climesh.BuildCacheHit {
		t.Errorf("after kiln sculpt the cache is a %s, want a hit", use)
	}
	slot := clicore.OpenBuildCache("a.sculpt.yaml", "sculpt", []string{"-seed", "3"})
	clitest1.WriteTestFile(t, "a.sculpt.yaml", draftSculpt+"# edited\n")
	slot.Store(filepath.Join(".", "a.glb"), nil)
	if _, _, ok := slot.Lookup(); ok {
		t.Error("a build that ran while its file changed was kept under the old content's key")
	}
}

// TestCheckKeepsItsReport checks that a second kiln check or inspect of an unchanged model writes the first one's report without building it, and that an edit to the file or to a file it refers to, another flag, -no-cache and a flag that writes a file all run it.
func TestCheckKeepsItsReport(t *testing.T) {
	t.Chdir(t.TempDir())
	cache := useBuildCache(t)
	clitest1.WriteTestFile(t, "a.sculpt.yaml", draftSculpt)
	clitest1.WriteTestFile(t, "b.assembly.yaml", "version: 1\nparts:\n  - {id: body, sculpt: a.sculpt.yaml}\n")
	run := func(args ...string) string {
		t.Helper()
		code, stdout, stderr := clitest1.RunCapture(t, args...)
		if code != clicore.ExitOK {
			t.Fatalf("%v: exit %d\n%s%s", args, code, stdout, stderr)
		}
		return stdout
	}
	reports := func() int {
		t.Helper()
		n := 0
		files, err := filepath.Glob(filepath.Join(cache, "*.json"))
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range files {
			if _, err := os.Stat(strings.TrimSuffix(f, ".json") + ".glb"); err != nil {
				n++
			}
		}
		return n
	}
	kept := 0
	for _, args := range [][]string{
		{"check", "a.sculpt.yaml"}, {"check", "a.sculpt.yaml", "-json"}, {"check", "a.sculpt.yaml", "-min-wall", "0.001"}, {"check", "b.assembly.yaml"}, {"inspect", "a.sculpt.yaml", "-json"},
	} {
		first := run(args...)
		if kept++; reports() != kept {
			t.Fatalf("%v kept %d reports, want %d", args, reports(), kept)
		}
		if again := strings.Replace(run(args...), `"buildCache": "hit"`, `"buildCache": "miss"`, 1); again != first {
			t.Errorf("%v again wrote\n%s\nfirst\n%s", args, again, first)
		}
		if fresh := run(append(args, "-no-cache")...); strings.Replace(fresh, `"buildCache": "off"`, `"buildCache": "miss"`, 1) != first {
			t.Errorf("%v -no-cache wrote\n%s\nfirst\n%s", args, fresh, first)
		}
		if reports() != kept {
			t.Errorf("%v again or with -no-cache kept another report", args)
		}
	}
	if doc := run("inspect", "a.sculpt.yaml", "-json"); !strings.Contains(doc, `"buildCache": "hit"`) {
		t.Errorf("the kept inspect report does not say it came from the cache:\n%s", doc)
	}
	run("check", "a.sculpt.yaml", "-report", "sarif", "-report-out", "r.sarif")
	if reports() != kept {
		t.Error("a check that writes a file was kept")
	}
	clitest1.WriteTestFile(t, "a.sculpt.yaml", strings.Replace(draftSculpt, "[0, 0.6, 0]", "[0, 0.36, 0]", 1))
	for _, file := range []string{"a.sculpt.yaml", "b.assembly.yaml"} {
		run("check", file)
		if kept++; reports() != kept {
			t.Errorf("after the sculpt was edited check %s was not run again", file)
		}
	}
	if out := run("check", "a.sculpt.yaml"); strings.Contains(out, diag.CodeSculptFragment) {
		t.Errorf("the report still names the piece the edit joined:\n%s", out)
	}
	clitest1.WriteTestFile(t, "bad.sculpt.yaml", draftSculpt+"  - {name: bad, shape: nothing}\n")
	for range 2 {
		if code, stdout, _ := clitest1.RunCapture(t, "check", "bad.sculpt.yaml"); code != clicore.ExitFailed || !strings.Contains(stdout, "nothing") {
			t.Errorf("a broken sculpt: exit %d\n%s", code, stdout)
		}
	}
}

// TestViewsReferenceOfAnAssembly checks that a draft of an assembly is held against its reference as kiln compare holds the full build, and names the part of each region.
func TestViewsReferenceOfAnAssembly(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	useBuildCache(t)
	clitest3.WriteDiscReference(t, dir, "front.png", 200, 120, 100, 60, 0.01, clitest1.Disc{X: -0.4, Y: 0, R: 0.3}, clitest1.Disc{X: 0.45, Y: 0, R: 0.4})
	clitest1.WriteTestFile(t, "pair.reference.yaml", "version: 1\nviews:\n  - view: front\n    image: front.png\n    metresPerPixel: 0.01\n    anchor: {pixel: [100, 60]}\n")
	clitest1.WriteTestFile(t, "ball.sculpt.yaml", "version: 1\nresolution: 64\nprimitives:\n  - {shape: sphere, radius: 0.3}\n")
	clitest1.WriteTestFile(t, "pair.assembly.yaml", "version: 1\nparts:\n  - {id: a, sculpt: ball.sculpt.yaml, pos: [-0.4, 0, 0]}\n  - {id: b, sculpt: ball.sculpt.yaml, pos: [0.45, 0, 0]}\n")
	_, cmp, _ := clitest3.RunCompare(t, "pair.assembly.yaml", "pair.reference.yaml", "-o", "cmp.png")
	code, doc := runViews(t, "pair.assembly.yaml", "-draft", "-ref", "pair.reference.yaml", "-size", "120", "-o", "v.png")
	if code != clicore.ExitOK || len(doc.Compare) != 1 || len(cmp.Views) != 1 {
		t.Fatalf("exit %d: %+v", code, doc)
	}
	got, want := doc.Compare[0], cmp.Views[0]
	if got.IoU < want.IoU-0.02 || got.IoU > want.IoU+0.02 || len(got.Regions) == 0 || got.Regions[0].Part == nil || !strings.HasPrefix(got.Regions[0].Part.Object, "b") {
		t.Errorf("views compares as %+v, kiln compare as %+v", got, want)
	}
}

// TestCompareSeesShells checks that kiln compare counts a sculpt's separate surfaces and names their primitives, and that a draft held against the same reference agrees with it.
func TestCompareSeesShells(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	useBuildCache(t)
	clitest3.WriteDiscReference(t, dir, "front.png", 200, 160, 100, 80, 0.01, clitest1.Disc{X: 0, Y: 0, R: 0.3}, clitest1.Disc{X: 0, Y: 0.4, R: 0.2})
	clitest1.WriteTestFile(t, "a.reference.yaml", "version: 1\nviews:\n  - view: front\n    image: front.png\n    metresPerPixel: 0.01\n    anchor: {pixel: [100, 80]}\n")
	clitest1.WriteTestFile(t, "a.sculpt.yaml", "version: 1\nresolution: 96\ngroups:\n  - {name: hair, surface: separate}\nprimitives:\n  - {shape: sphere, radius: 0.3}\n  - {shape: sphere, pos: [0, 0.4, 0], radius: 0.2, group: hair}\n  - {name: lock, shape: sphere, pos: [0.3, 0.45, 0], radius: 0.15, group: hair}\n")
	_, cmp, _ := clitest3.RunCompare(t, "a.sculpt.yaml", "a.reference.yaml", "-o", "cmp.png")
	code, doc := runViews(t, "a.sculpt.yaml", "-draft", "-ref", "a.reference.yaml", "-size", "120", "-o", "v.png")
	if code != clicore.ExitOK || len(doc.Compare) != 1 || len(cmp.Views) != 1 {
		t.Fatalf("exit %d: %+v", code, doc)
	}
	for name, v := range map[string]clibakemaps.CompareView{"compare": cmp.Views[0], "views": doc.Compare[0]} {
		// The lock's part outside the two discs is all the model has too much; the overlap is 0.86, and 0.65 without the hair.
		if v.IoU < 0.82 || v.IoU > 0.9 || len(v.Regions) == 0 || v.Regions[0].Part == nil || len(v.Regions[0].Part.Primitives) == 0 || v.Regions[0].Part.Primitives[0].Path != "primitives[2]" {
			t.Errorf("%s: %+v", name, v)
		}
	}
	if d := doc.Compare[0].IoU - cmp.Views[0].IoU; d < -0.02 || d > 0.02 {
		t.Errorf("the draft overlaps by %v, the exact shapes by %v", doc.Compare[0].IoU, cmp.Views[0].IoU)
	}
}
