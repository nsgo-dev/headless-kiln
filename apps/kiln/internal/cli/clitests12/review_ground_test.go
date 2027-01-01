package clitests12

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
)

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
