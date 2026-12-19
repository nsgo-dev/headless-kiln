package clitest4

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
)

// fitFixture writes 32x32 front and top references of a sphere of radius 0.3 at x = 0.1, 0.03 m per pixel, and a sculpt of a sphere of radius 0.25 at the origin, and returns the sculpt and reference paths.
func FitFixture(t *testing.T, views ...string) (sculpt, ref string) {
	t.Helper()
	dir := t.TempDir()
	if len(views) == 0 {
		views = []string{"front", "top"}
	}
	var b strings.Builder
	b.WriteString("version: 1\nviews:\n")
	for _, v := range views {
		// The disc is symmetric about the image's horizontal axis, so the same image serves the front view (x right, y up) and the top view (x right, -z up).
		clitest3.WriteDiscReference(t, dir, v+".png", 32, 32, 16, 16, 0.03, clitest1.Disc{X: 0.1, Y: 0, R: 0.3})
		b.WriteString("  - view: " + v + "\n    image: " + v + ".png\n    metresPerPixel: 0.03\n    anchor: {pixel: [16, 16]}\n")
	}
	ref = clitest1.WriteTestFile(t, filepath.Join(dir, "ball.reference.yaml"), b.String())
	sculpt = clitest1.WriteTestFile(t, filepath.Join(dir, "ball.sculpt.yaml"), "# A ball to fit.\nversion: 1\nresolution: 48\nprimitives:\n  - {shape: sphere, pos: [0, 0, 0], radius: 0.25}   # the ball\n")
	return sculpt, ref
}
