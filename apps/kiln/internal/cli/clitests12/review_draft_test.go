package clitests12

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderanime"
)

// TestReviewDraftsSculpts builds a sculpt coarsely for a look and in full for -glb, says which, and gives a close-up that would blur the smaller maps larger ones.
func TestReviewDraftsSculpts(t *testing.T) {
	dir := t.TempDir()
	plinth, egg := filepath.Join(dir, "plinth.cad.yaml"), filepath.Join(dir, "egg.sculpt.yaml")
	clitest2.WriteFile(t, plinth, reviewPlinth)
	clitest2.WriteFile(t, egg, strings.Replace(strings.Replace(reviewEgg, "resolution: 24", "resolution: 96", 1), "roughness: 0.6", "surface: stone", 1))
	sheet := filepath.Join(dir, "look.png")
	code, look := reviewJSON(t, egg, "-o", sheet, "-maps", "64")
	if code != clicore.ExitOK || !look.Draft {
		t.Fatalf("a look at a sculpt: exit %d, draft %t", code, look.Draft)
	}
	code, full := reviewJSON(t, egg, "-glb", filepath.Join(dir, "egg.glb"), "-o", sheet, "-maps", "64")
	if code != clicore.ExitOK || full.Draft || look.Triangles*3 > full.Triangles {
		t.Errorf("the full build: exit %d, draft %t, %d triangles after %d in the draft", code, full.Draft, full.Triangles, look.Triangles)
	}
	if code, both := reviewJSON(t, plinth, egg, "-o", sheet, "-maps", "64"); code != clicore.ExitOK || !both.Draft {
		t.Errorf("a look at two files: exit %d, draft %t", code, both.Draft)
	}
	if code, cad := reviewJSON(t, plinth, "-o", sheet); code != clicore.ExitOK || cad.Draft {
		t.Errorf("a look at a CAD file: exit %d, draft %t", code, cad.Draft)
	}
	if code, stdout, stderr := clitest1.RunCapture(t, "review", egg, "-size", "40", "-device", "cpu", "-maps", "64", "-o", sheet); code != clicore.ExitOK || !strings.Contains(stdout, "draft: sculpts have half the grid") {
		t.Errorf("the report does not say that it shows a draft: exit %d\n%s%s", code, stdout, stderr)
	}
}

// TestReviewDrawsAtOnce draws sheets whose views come one after another, as few cores take them, and several at once on copies of the model, as many do: a model as it stands, one beside its source, and one posed by clips, each of which starts from rest whatever the one before it moved.
func TestReviewDrawsAtOnce(t *testing.T) {
	dir := clitest3.ClipRig(t)
	for _, kind := range []string{"walk", "jump"} {
		clitest3.ClipRun(t, dir, kind)
	}
	egg := filepath.Join(dir, "egg.sculpt.yaml")
	if err := os.WriteFile(egg, []byte(reviewEgg), 0o644); err != nil {
		t.Fatal(err)
	}
	still, rig := filepath.Join(dir, "egg.glb"), filepath.Join(dir, "rig.glb")
	if code, _, stderr := clitest1.RunCapture(t, "sculpt", egg, "-o", still); code != clicore.ExitOK {
		t.Fatal(stderr)
	}
	defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(0))
	defer func(kept func() string) { clicore.BuildCacheDir = kept }(clicore.BuildCacheDir)
	for _, args := range [][]string{{still}, {still, "-source", rig}, {rig}} {
		want := ""
		for _, cores := range []int{4, 24} {
			runtime.GOMAXPROCS(cores)
			fresh := t.TempDir()
			clicore.BuildCacheDir = func() string { return fresh }
			sheet := filepath.Join(dir, "look.png")
			if code, stdout, stderr := clitest1.RunCapture(t, append([]string{"review", "-o", sheet, "-size", "96", "-device", "cpu"}, args...)...); code != clicore.ExitOK {
				t.Fatalf("review %q on %d cores: exit %d\n%s%s", args, cores, code, stdout, stderr)
			}
			if got := renderanime.PixelHash(clitest1.ReadPNG(t, sheet)); want == "" {
				want = got
			} else if got != want {
				t.Errorf("review %q draws another sheet on %d cores", args, cores)
			}
		}
	}
}
