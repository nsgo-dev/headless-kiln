package clitests12

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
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
