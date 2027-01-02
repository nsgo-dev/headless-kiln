package clitests12

import (
	"bytes"
	"image"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clireview"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/partnodes"
)

const (
	reviewPlinth = `version: 1
name: plinth
materials:
  oak_wood: {color: '#8a5a32', roughness: 0.7}
  body: {color: '#b08d3c', roughness: 0.3, metallic: 1}
parts:
  - {name: block, material: oak_wood, primitive: box, size: [0.4, 0.2, 0.4], pos: [0, 0.1, 0]}
  - {name: plate, material: body, primitive: box, size: [0.2, 0.05, 0.01], pos: [0, 0.1, 0.205]}
`
	reviewEgg = `version: 1
name: egg
resolution: 24
materials:
  - {name: shell, color: '#3c6e8a', roughness: 0.6}
primitives:
  - {name: egg, shape: ellipsoid, radii: [0.1, 0.14, 0.1], pos: [0, 0.33, 0], material: shell}
`
)

// reviewJSON runs kiln review on small tiles and returns its report.
func reviewJSON(t *testing.T, args ...string) (int, clireview.ReviewResult) {
	t.Helper()
	code, stdout, stderr := clitest1.RunCapture(t, append([]string{"review", "-size", "40", "-device", "cpu", "-json"}, args...)...)
	var doc clireview.ReviewResult
	if stdout == "" {
		t.Fatalf("review %q: exit %d, no report\n%s", args, code, stderr)
	}
	clitest1.DecodeOne(t, stdout, &doc)
	return code, doc
}

// TestReviewBuildsOneModel makes one .glb of a CAD file and a sculpt, shows what was asked for from close by, and gives one file the bytes that the commands for each step give it.
func TestReviewBuildsOneModel(t *testing.T) {
	dir := t.TempDir()
	plinth, egg := filepath.Join(dir, "plinth.cad.yaml"), filepath.Join(dir, "egg.sculpt.yaml")
	clitest2.WriteFile(t, plinth, reviewPlinth)
	clitest2.WriteFile(t, egg, reviewEgg)
	glb, sheet := filepath.Join(dir, "thing.glb"), filepath.Join(dir, "look.png")
	code, doc := reviewJSON(t, plinth, egg, "-glb", glb, "-o", sheet, "-maps", "64", "-as", "body=brushed,nothing=stone", "-skip", "plat*,oak*", "-at", "plate", "-at", "egg", "-at", "0,0.2,0.2,0.05", "-at", "orbit=180,10 on=block zoom=2", "-at", "lampshade", "-at", "oak_wood")
	if code != clicore.ExitOK || doc.Model != glb || doc.File != sheet || len(doc.Files) != 2 {
		t.Fatalf("review of two files: exit %d, %+v", code, doc)
	}
	// One draw call for each of the three materials.
	if doc.Parts != 3 {
		t.Errorf("the model has %d parts, want one for each of 3 materials", doc.Parts)
	}
	var warned []string
	for _, d := range doc.Diagnostics {
		if d.Code == diag.CodeReviewAtUnknown || d.Code == diag.CodeTextureAsUnused {
			warned = append(warned, d.Code)
			if !strings.Contains(d.Message, "oak_wood") {
				t.Errorf("%s does not say what there is: %s", d.Code, d.Message)
			}
		}
	}
	slices.Sort(warned)
	if want := []string{diag.CodeReviewAtUnknown, diag.CodeTextureAsUnused, diag.CodeTextureAsUnused}; !slices.Equal(warned, want) {
		t.Errorf("warnings %q, want %q", warned, want)
	}
	// Five close-ups take a second row.
	if got := clitest1.ReadPNG(t, sheet).Bounds().Size(); got != image.Pt(4*40+6, 4*40+6) {
		t.Errorf("the sheet is %v", got)
	}
	code, stdout, stderr := clitest1.RunCapture(t, "review", plinth, egg, "-glb", glb, "-maps", "64", "-o", sheet, "-size", "40", "-device", "cpu", "-at", "lampshade")
	if lines := strings.Split(strings.TrimSpace(stdout), "\n"); code != clicore.ExitOK || len(lines) > 18 || !strings.Contains(stdout, glb+" written: ") || !strings.Contains(stdout, "review-at-unknown") {
		t.Errorf("review printed, exit %d\n%s%s", code, stdout, stderr)
	}

	plain, dressed, one := filepath.Join(dir, "plain", "plinth.glb"), filepath.Join(dir, "dressed.glb"), filepath.Join(dir, "one.glb")
	hatched, alone := filepath.Join(dir, "hatched.glb"), filepath.Join(dir, "alone.glb")
	for _, args := range [][]string{
		{"cad", plinth, "-parts", "-o", plain},
		{"texture", "-auto", plain, "-wear", "0.3", "-o", dressed},
		{"review", plinth, "-glb", one, "-wear", "0.3", "-o", sheet, "-size", "40", "-device", "cpu"},
		{"sculpt", egg, "-o", hatched},
		{"review", egg, "-glb", alone, "-maps", "auto", "-o", sheet, "-size", "40"},
	} {
		if code, _, stderr := clitest1.RunCapture(t, args...); code != clicore.ExitOK {
			t.Fatalf("kiln %s: exit %d\n%s", args[0], code, stderr)
		}
	}
	for i, pair := range [][2]string{{dressed, one}, {hatched, alone}} {
		a, errA := os.ReadFile(pair[0])
		if errA == nil {
			// Review textures the single parts of a CAD file, too, before it puts them in their nodes.
			a, _, errA = partnodes.Group(a)
		}
		if errA == nil {
			a, _, errA = partnodes.Light(a, i == 0)
		}
		b, errB := os.ReadFile(pair[1])
		if errA != nil || errB != nil || !bytes.Equal(a, b) {
			t.Errorf("%s has %d bytes and %s %d (%v, %v), want the same", filepath.Base(pair[0]), len(a), filepath.Base(pair[1]), len(b), errA, errB)
		}
	}
}

// TestReviewFailedBuild deletes the sheet that would pass for a new one, keeps the last good model and says so, and leaves both alone when the call itself is wrong.
func TestReviewFailedBuild(t *testing.T) {
	dir := t.TempDir()
	plinth, egg := filepath.Join(dir, "plinth.cad.yaml"), filepath.Join(dir, "egg.sculpt.yaml")
	clitest2.WriteFile(t, plinth, reviewPlinth)
	clitest2.WriteFile(t, egg, strings.Replace(reviewEgg, "material: shell}", "material: yolk}", 1))
	glb, sheet := filepath.Join(dir, "thing.glb"), filepath.Join(dir, "look.png")
	if code, _, stderr := clitest1.RunCapture(t, "review", plinth, "-glb", glb, "-o", sheet, "-size", "40", "-device", "cpu"); code != clicore.ExitOK {
		t.Fatalf("exit %d\n%s", code, stderr)
	}
	good, err := os.ReadFile(glb)
	if err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"-wear", "2"}, {"-as", "body=cheese"}, {"-at", "1,2"}, {"-texture", "off", "-wear", "0.5"}, {"-maps", "100"}, {"-skip", "["}, {"-glb", plinth}} {
		if code, _, _ := clitest1.RunCapture(t, append([]string{"review", plinth, egg, "-glb", glb, "-o", sheet}, args...)...); code != clicore.ExitUsage {
			t.Errorf("review %q: exit %d, want ExitUsage", args, code)
		}
		if _, err := os.Stat(sheet); err != nil {
			t.Fatalf("review %q deleted the sheet: %v", args, err)
		}
	}
	code, stdout, stderr := clitest1.RunCapture(t, "review", plinth, egg, "-glb", glb, "-o", sheet, "-size", "40", "-device", "cpu")
	if code != clicore.ExitFailed || stdout != "" || !strings.HasPrefix(stderr, "kiln review: "+glb+" was not written; the file of that name is from an earlier run\n"+egg+":") || !strings.Contains(stderr, "yolk") {
		t.Errorf("a build that fails: exit %d\n%s%s", code, stdout, stderr)
	}
	if _, err := os.Stat(sheet); !os.IsNotExist(err) {
		t.Errorf("the sheet of the earlier run is still there: %v", err)
	}
	if now, err := os.ReadFile(glb); err != nil || !bytes.Equal(now, good) {
		t.Errorf("the last good model changed: %v", err)
	}
	// -o names a file that is no picture by mistake.
	if clitest1.RunCapture(t, "review", egg, "-o", plinth); !fileThere(plinth) {
		t.Error("a failed review deleted a file that is no picture")
	}
}

// TestReviewNamesEveryFailedFile reviews a good file with three that do not build, one of them a sculpt: one answer names all three. So it is with files that are not there.
func TestReviewNamesEveryFailedFile(t *testing.T) {
	dir := t.TempDir()
	good, size, lacks, egg := filepath.Join(dir, "good.cad.yaml"), filepath.Join(dir, "size.cad.yaml"), filepath.Join(dir, "lacks.cad.yaml"), filepath.Join(dir, "egg.sculpt.yaml")
	clitest2.WriteFile(t, good, reviewPlinth)
	clitest2.WriteFile(t, size, strings.Replace(reviewPlinth, "size: [0.4, 0.2, 0.4]", "size: [0.4, -0.2, 0.4]", 1))
	clitest2.WriteFile(t, lacks, strings.Replace(reviewPlinth, "material: body, primitive", "material: brass, primitive", 1))
	clitest2.WriteFile(t, egg, strings.Replace(reviewEgg, "material: shell}", "material: yolk}", 1))
	code, _, stderr := clitest1.RunCapture(t, "review", good, size, lacks, egg, "-o", filepath.Join(dir, "look.png"), "-size", "40", "-device", "cpu")
	if code == clicore.ExitOK {
		t.Fatal("files that do not build passed")
	}
	for _, f := range []string{size, lacks, egg} {
		if !strings.Contains(stderr, f) {
			t.Errorf("the answer does not name %s:\n%s", filepath.Base(f), stderr)
		}
	}
	if strings.Contains(stderr, good) {
		t.Errorf("the answer names the file that builds:\n%s", stderr)
	}
	if _, _, stderr := clitest1.RunCapture(t, "review", filepath.Join(dir, "gone.cad.yaml"), good, filepath.Join(dir, "lost.cad.yaml")); !strings.Contains(stderr, "gone.cad.yaml") || !strings.Contains(stderr, "lost.cad.yaml") {
		t.Errorf("the answer does not name both files that are not there:\n%s", stderr)
	}
}

func fileThere(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// TestReviewShowsClips gives each of four clips three moments of its own, on a sheet that stays within what an agent reads at once, says of the skeleton and the clips what has to be known, and shows a named moment from close by.
func TestReviewShowsClips(t *testing.T) {
	dir := clitest3.ClipRig(t)
	for _, kind := range []string{"idle", "walk", "run", "jump"} {
		clitest3.ClipRun(t, dir, kind)
	}
	rig, sheet := filepath.Join(dir, "rig.glb"), filepath.Join(dir, "look.png")
	code, stdout, stderr := clitest1.RunCapture(t, "review", rig, "-o", sheet, "-size", "40", "-device", "cpu")
	if code != clicore.ExitOK || strings.Contains(stdout, "clips not shown: ") || !strings.Contains(stdout, "\nskeleton: ") || !strings.Contains(stdout, "\nclips: idle ") || strings.Contains(stdout, "\nunchanged: ") {
		t.Fatalf("review of a rig: exit %d\n%s%s", code, stdout, stderr)
	}
	img := clitest1.ReadPNG(t, sheet)
	if got := img.Bounds().Size(); got != image.Pt(4*40+6, 6*40+10) {
		t.Errorf("the sheet is %v, want three rows for the clips", got)
	}
	if code, doc := reviewJSON(t, rig, "-o", sheet); code != clicore.ExitOK || len(doc.Clips) != 4 || doc.Motion == nil || len(doc.Motion.Clips) != 4 || !doc.Motion.Clips[1].Loops || doc.Motion.Clips[1].StepsPerMinute < 90 || doc.Motion.Clips[1].StepsPerMinute > 140 || doc.Motion.Clips[3].StepsPerMinute != 0 || doc.Motion.Bones == 0 {
		t.Errorf("clips %q, motion %+v, exit %d", doc.Clips, doc.Motion, code)
	}
	// A moment of a clip is a tile below the standard views, and the model is said to be the one seen before.
	code, stdout, stderr = clitest1.RunCapture(t, "review", rig, "-o", sheet, "-size", "40", "-device", "cpu", "-at", "clip=WALK t=30%", "-at", "clip=run t=0.1 orbit=90,5 on=left knee", "-at", "clip=run shin_r")
	if code != clicore.ExitOK || strings.Contains(stdout+stderr, "review-at-unknown") || !strings.Contains(stdout, "\nunchanged: ") {
		t.Errorf("moments: exit %d\n%s%s", code, stdout, stderr)
	}
	// A clip that is not there costs its tile and not the sheet, and the text names those that are.
	if code, stdout, _ := clitest1.RunCapture(t, "review", rig, "-o", sheet, "-size", "40", "-device", "cpu", "-at", "clip=dance t=1"); code != clicore.ExitOK || !strings.Contains(stdout, "it has the clips idle, walk, run, jump") {
		t.Errorf("a clip that is not there: exit %d\n%s", code, stdout)
	}
	if code, _, _ := clitest1.RunCapture(t, "review", rig, "-o", sheet, "-at", "clip=walk t=half"); code != clicore.ExitUsage {
		t.Errorf("t=half: exit %d, want ExitUsage", code)
	}
}

// TestReviewLiftsFlushParts joins a frame of flush beams, whose cut ends are another material than the sides they lie in one plane with, and a bar flush with the pane behind it: nothing in the model that is handed over may flicker.
func TestReviewLiftsFlushParts(t *testing.T) {
	dir := t.TempDir()
	frame, lamp, glb := filepath.Join(dir, "frame.cad.yaml"), filepath.Join(dir, "lamp.cad.yaml"), filepath.Join(dir, "both.glb")
	clitest2.WriteFile(t, frame, `version: 1
materials: {oak: {color: '#6a4429'}}
parts:
  - {name: long, material: oak, primitive: box, size: [.6, .06, .06], move: [0, 0, .27], pattern: {kind: mirror, axis: z}}
  - {name: short, material: oak, primitive: box, size: [.06, .06, .6], move: [.27, 0, 0], pattern: {kind: mirror, axis: x}}
`)
	clitest2.WriteFile(t, lamp, `version: 1
materials:
  oak: {color: '#6a4429'}
  lamp_glow: {color: '#ffc765', emissive: '#ff9a2e'}
parts:
  - {name: pane, material: lamp_glow, primitive: box, size: [.24, .28, .03]}
  - {name: bar, material: oak, primitive: box, size: [.016, .28, .05], move: [0, 0, .005]}
`)
	code, doc := reviewJSON(t, frame, lamp, "-glb", glb, "-o", filepath.Join(dir, "look.png"))
	if code != clicore.ExitOK {
		t.Fatalf("exit %d: %+v", code, doc.Diagnostics)
	}
	for _, d := range doc.Diagnostics {
		if d.Code == diag.CodeCoplanarOverlap || d.Code == diag.CodeAssetTopology {
			t.Errorf("%s: %s", d.Code, d.Message)
		}
	}
	// The closed beams and boards are closed still.
	if code, stdout, stderr := clitest1.RunCapture(t, "check", "-require-whole-watertight", glb); code != clicore.ExitOK {
		t.Errorf("check: exit %d\n%s%s", code, stdout, stderr)
	}
}

// TestReviewSharesMaterials writes two materials that differ only in their colour as one, and still finds each of them, and the parts, by its old name.
func TestReviewSharesMaterials(t *testing.T) {
	dir := t.TempDir()
	file, glb := filepath.Join(dir, "crate.cad.yaml"), filepath.Join(dir, "crate.glb")
	clitest2.WriteFile(t, file, `version: 1
materials:
  red_paint: {color: '#a02018', roughness: .6}
  blue_paint: {color: '#1c3c90', roughness: .6}
  chrome: {color: '#c8c8c8', metallic: 1, roughness: .1}
parts:
  - name: box
    parts:
      - {name: crate, material: red_paint, primitive: box, size: [.4, .3, .4]}
      - {name: lid, material: blue_paint, primitive: box, size: [.4, .05, .4], move: [0, .2, 0]}
      - {name: knob, material: chrome, primitive: box, size: [.05, .05, .05], move: [0, .26, 0]}
      - {name: label, material: blue_paint, primitive: box, size: [.1, .1, .02], move: [0, 0, .19]}
`)
	code, doc := reviewJSON(t, file, "-texture", "off", "-glb", glb, "-o", filepath.Join(dir, "look.png"))
	if code != clicore.ExitOK || doc.Weight == nil {
		t.Fatalf("exit %d: %+v", code, doc)
	}
	if doc.Weight.Materials != 2 || doc.Weight.Shared != 1 {
		t.Errorf("the model has %d materials, %d of them shared away, want 2 and 1", doc.Weight.Materials, doc.Weight.Shared)
	}
	// The front of the blue label lies in the front of the red crate, which flickers in one material as in two.
	if _, stdout, stderr := clitest1.RunCapture(t, "check", glb); !strings.Contains(stdout+stderr, diag.CodeCoplanarOverlap) || !strings.Contains(stdout+stderr, `(material "red_paint")`) || !strings.Contains(stdout+stderr, `(material "blue_paint")`) {
		t.Errorf("check does not see the label in the crate's side:\n%s%s", stdout, stderr)
	}
	args := []string{glb, "-o", filepath.Join(dir, "again.png")}
	for _, name := range []string{"red_paint", "blue_paint", "chrome", "box", "crate", "lid", "knob"} {
		args = append(args, "-at", name)
	}
	code, doc = reviewJSON(t, args...)
	if code != clicore.ExitOK {
		t.Fatalf("review of the file: exit %d, %+v", code, doc.Diagnostics)
	}
	for _, d := range doc.Diagnostics {
		if d.Code == diag.CodeReviewAtUnknown {
			t.Errorf("%s: %s", d.Code, d.Message)
		}
	}
}

// TestReviewSaysWhyABuildFails checks that the fault of a file that review builds comes alone, with its place and what to do, and without how review is called.
func TestReviewSaysWhyABuildFails(t *testing.T) {
	dir := t.TempDir()
	plinth, egg := filepath.Join(dir, "plinth.cad.yaml"), filepath.Join(dir, "egg.sculpt.yaml")
	clitest2.WriteFile(t, plinth, strings.Replace(reviewPlinth, "roughness: 0.7}", "roughness: 0.7, coats: [{where: rust, from: shell}]}", 1))
	clitest2.WriteFile(t, egg, reviewEgg)
	code, stdout, stderr := clitest1.RunCapture(t, "review", "-size", "40", "-device", "cpu", plinth, egg, "-o", filepath.Join(dir, "look.png"))
	out := stdout + stderr
	for _, want := range []string{"plinth.cad.yaml:4:70: ", `names "shell"`, "it has block, body, oak_wood, plate", "into this file"} {
		if !strings.Contains(out, want) {
			t.Errorf("review does not say %q:\n%s", want, out)
		}
	}
	if code == clicore.ExitOK || strings.Contains(out, "no report") || strings.Contains(out, "JSON") || strings.Contains(out, "Usage") || strings.Contains(out, "-glb") {
		t.Errorf("exit %d, with more than the fault:\n%s", code, out)
	}
}
