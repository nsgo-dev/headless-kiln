package clitests12

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
)

// TestReviewFindsSculptNames shows a primitive and a group of a sculpt by the names its file gives them, also of the .glb built of it, and lists them for a name that is not there.
func TestReviewFindsSculptNames(t *testing.T) {
	dir := t.TempDir()
	src, glb := filepath.Join(dir, "jar.sculpt.yaml"), filepath.Join(dir, "jar.glb")
	clitest2.WriteFile(t, src, `version: 1
name: jar
resolution: 48
mirror: x
groups:
  - {name: handles, k: 0.01}
primitives:
  - {name: belly, shape: sphere, pos: [0, 0.2, 0], radius: 0.2}
  - {name: grip, group: handles, shape: sphere, pos: [0.25, 0.25, 0], radius: 0.04}
  - {name: crest, shape: sphere, pos: [0, 0.42, 0], radius: 0.05, mirror: false}
`)
	sheet := filepath.Join(dir, "look.png")
	for _, file := range [][]string{{src, "-glb", glb}, {glb}} {
		code, doc := reviewJSON(t, append(slices.Clip(file), "-o", sheet, "-at", "crest", "-at", "handles", "-at", "grip")...)
		if code != clicore.ExitOK {
			t.Fatalf("%s: exit %d %+v", file[0], code, doc.Diagnostics)
		}
		for _, d := range doc.Diagnostics {
			if d.Code == diag.CodeReviewAtUnknown {
				t.Errorf("%s: %s", file[0], d.Message)
			}
		}
	}
	code, doc := reviewJSON(t, src, "-o", sheet, "-at", "orbit=75,10 at=0,.42,0,.06", "-at", "orbit=20,5 at=crest")
	if code != clicore.ExitOK || slices.ContainsFunc(doc.Diagnostics, func(d diag.Diagnostic) bool { return d.Code == diag.CodeReviewAtUnknown }) {
		t.Errorf("a camera with at=: exit %d %+v", code, doc.Diagnostics)
	}
	code, doc = reviewJSON(t, src, "-o", sheet, "-at", "spout")
	if code != clicore.ExitOK || !slices.ContainsFunc(doc.Diagnostics, func(d diag.Diagnostic) bool {
		return d.Code == diag.CodeReviewAtUnknown && strings.Contains(d.Message, "belly, handles, grip, crest")
	}) {
		t.Errorf("a name that is not there: exit %d %+v", code, doc.Diagnostics)
	}
}

// TestReviewStandsAModel reviews a finished model with -ground: the sheet and -glb show it on y = 0, the file stays as it was, and one that stands there already is not moved.
func TestReviewStandsAModel(t *testing.T) {
	dir := t.TempDir()
	egg, high := filepath.Join(dir, "egg.sculpt.yaml"), filepath.Join(dir, "egg.glb")
	clitest2.WriteFile(t, egg, reviewEgg)
	if code, _ := reviewJSON(t, egg, "-glb", high, "-maps", "64", "-o", filepath.Join(dir, "egg.png")); code != clicore.ExitOK {
		t.Fatalf("building the egg: exit %d", code)
	}
	before, err := os.ReadFile(high)
	if err != nil {
		t.Fatal(err)
	}
	low := func(path string) float64 {
		t.Helper()
		sc, _, _, err := cliassemble2.LoadModelScene(path, "", 1, clicore.ModelVars{})
		if err != nil || sc == nil {
			t.Fatalf("%s: %v", path, err)
		}
		box, _ := scenemesh.RestWorldBounds(sc.Built)
		return float64(box.Min.Y)
	}
	standing, sheet := filepath.Join(dir, "standing.glb"), filepath.Join(dir, "look.png")
	code, doc := reviewJSON(t, high, "-ground", "-glb", standing, "-o", sheet, "-at", "0,0.14,0,0.1")
	if code != clicore.ExitOK || math.Abs(doc.Raised+low(high)) > 1e-6 || doc.Raised > -0.15 {
		t.Errorf("review -ground: exit %d, raised %g from %g", code, doc.Raised, low(high))
	}
	if y := low(standing); math.Abs(y) > 1e-5 {
		t.Errorf("the model that -glb wrote stands at y = %g", y)
	}
	if after, err := os.ReadFile(high); err != nil || string(after) != string(before) {
		t.Errorf("-ground changed the file it was given: %v", err)
	}
	if code, doc = reviewJSON(t, standing, "-ground", "-o", sheet); code != clicore.ExitOK || doc.Raised != 0 {
		t.Errorf("a model on the ground was raised by %g: exit %d", doc.Raised, code)
	}
	// A source is compared where the reduced model stands.
	_, off := reviewJSON(t, high, "-source", high, "-o", sheet)
	if _, doc = reviewJSON(t, high, "-source", high, "-ground", "-o", sheet); len(doc.Findings) != len(off.Findings) {
		t.Errorf("-ground with -source: %d findings, want %d", len(doc.Findings), len(off.Findings))
	}
	code, stdout, stderr := clitest1.RunCapture(t, "review", high, "-ground", "-size", "40", "-device", "cpu", "-o", sheet)
	if code != clicore.ExitOK || !strings.Contains(stdout, "from where it was, for this sheet only") {
		t.Errorf("the report does not say that the file still floats: exit %d\n%s%s", code, stdout, stderr)
	}
}

// TestSculptNaturalTubes builds a group whose detail follows its tubes as the sculpt that says so on each of them, and takes segments on a tube with points, which has no use for it. A file that is not there is said to be missing.
func TestSculptNaturalTubes(t *testing.T) {
	dir := t.TempDir()
	const flow = "{type: ridged, amplitude: 0.003, scale: 0.02, flow: {tube: true}}"
	build := func(name, group, segments, own string) []byte {
		src, out := filepath.Join(dir, name+".sculpt.yaml"), filepath.Join(dir, name+".glb")
		clitest2.WriteFile(t, src, `version: 1
name: braid
resolution: 64
groups:
  - {name: hair, k: 0`+group+`}
primitives:
  - {shape: sphere, radius: 0.1}
  - {shape: tube, group: hair`+segments+`, points: [{pos: [0.1, 0, 0], radius: 0.03}, {pos: [0.2, 0.1, 0], radius: 0.03}, {pos: [0.3, 0, 0], radius: 0.01}]`+own+`}
  - {shape: tube, group: hair, from: [0.1, 0, 0.1], to: [0.3, 0.1, 0.1], radius: 0.02`+own+`}
`)
		if code, stdout, stderr := clitest1.RunCapture(t, "sculpt", src, "-o", out); code != clicore.ExitOK {
			t.Fatalf("%s: exit %d\n%s%s", name, code, stdout, stderr)
		}
		raw, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	each := build("each", "", "", ", detail: ["+flow+"]")
	if group := build("group", ", detail: ["+flow+"]", ", segments: 40", ""); !bytes.Equal(group, each) {
		t.Errorf("a group's detail along its tubes builds %d bytes, want the %d of the same detail on each tube", len(group), len(each))
	}
	if plain := build("plain", "", "", ""); bytes.Equal(plain, each) {
		t.Error("detail along the tubes changes nothing")
	}
	code, _, stderr := clitest1.RunCapture(t, "views", filepath.Join(dir, "none.cad.yaml"), "-o", filepath.Join(dir, "none.png"))
	if code == clicore.ExitOK || !strings.Contains(stderr, "none.cad.yaml") || strings.Contains(stderr, "report") {
		t.Errorf("a file that is not there: exit %d\n%s", code, stderr)
	}
}
