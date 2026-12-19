package clitests5

import (
	"fmt"
	"image"
	"math"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
)

// TestAutoFramingScalesWithBounds renders a 5 mm and a 5 m box through kiln cad -preview, and the 5 mm box again through kiln import, and checks the small box fills the frame as the large one does rather than shrinking to a speck behind a minimum camera distance or vanishing behind a fixed near plane.
func TestAutoFramingScalesWithBounds(t *testing.T) {
	dir := t.TempDir()
	coverage := map[string]float64{}
	for _, units := range []string{"mm", "m"} {
		path := filepath.Join(dir, "box-"+units+".cad.yaml")
		clitest2.WriteFile(t, path, fmt.Sprintf("version: 1\nname: box\nunits: %s\nparts:\n  - name: body\n    primitive: box\n    size: [5, 5, 5]\n", units))
		glb := filepath.Join(dir, "box-"+units+".glb")
		png := filepath.Join(dir, "box-"+units+".png")
		if code, _, stderr := clitest1.RunCapture(t, "cad", path, "-o", glb, "-preview", png, "-size", "64x48"); code != clicore.ExitOK {
			t.Fatalf("cad %s: exit %d, stderr=%s", path, code, stderr)
		}
		coverage[units] = silhouetteCoverage(clitest1.ReadPNG(t, png))
	}
	t.Logf("silhouette coverage: 5 mm %.3f, 5 m %.3f", coverage["mm"], coverage["m"])
	if coverage["mm"] < 0.2 {
		t.Errorf("5 mm box covers %.3f of the preview, want at least 0.2", coverage["mm"])
	}
	if math.Abs(coverage["mm"]-coverage["m"]) > 0.02 {
		t.Errorf("5 mm box covers %.3f of the preview and 5 m box %.3f; framing should not depend on scale", coverage["mm"], coverage["m"])
	}

	png := filepath.Join(dir, "import.png")
	if code, _, stderr := clitest1.RunCapture(t, "import", filepath.Join(dir, "box-mm.glb"), "-o", filepath.Join(dir, "box.scene.yaml"), "-floor=false", "-preview", png, "-size", "64x48"); code != clicore.ExitOK {
		t.Fatalf("import: exit %d, stderr=%s", code, stderr)
	}
	if c := silhouetteCoverage(clitest1.ReadPNG(t, png)); c < 0.2 {
		t.Errorf("imported 5 mm box covers %.3f of the preview, want at least 0.2", c)
	}
}

// silhouetteCoverage is the fraction of img's pixels that differ from its top-left corner, taken as the background.
func silhouetteCoverage(img *image.RGBA) float64 {
	b := img.Bounds()
	bg := img.RGBAAt(b.Min.X, b.Min.Y)
	diff := func(a, b uint8) int { return int(max(a, b) - min(a, b)) }
	n := 0
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			c := img.RGBAAt(x, y)
			if diff(c.R, bg.R)+diff(c.G, bg.G)+diff(c.B, bg.B) > 24 {
				n++
			}
		}
	}
	return float64(n) / float64(b.Dx()*b.Dy())
}
