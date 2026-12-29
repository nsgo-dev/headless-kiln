package clitests14

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
)

// A flag that only changes a preview is a usage error without the preview, so that nobody waits for its effect on the other outputs.
func TestPreviewFlagsNeedPreview(t *testing.T) {
	out := filepath.Join(t.TempDir(), "out")
	for _, args := range [][]string{
		{"texspritelight", "-in", "hero.png", "-out-dir", out, "-light-color", "#ffe0b0"},
		{"texspritelight", "-in", "hero.png", "-out-dir", out, "-ambient", "#202030"},
		{"texspritelight", "-in", "hero.png", "-out-dir", out, "-occluder", "0,0,4,4"},
		{"interiormap", "-atlas", out + ".png", "-preview-size", "320x240"},
		{"spritestack", "crate.glb", "-o", out + ".png", "-preview-scale", "2"},
		{"import", "crate.glb", "-o", out + ".scene.yaml", "-size", "64"},
	} {
		if code, _, stderr := clitest1.RunCapture(t, args...); code != clicore.ExitUsage || !strings.Contains(stderr, "needs -preview") {
			t.Errorf("%v: exit %d, want a usage error that asks for -preview, got %q", args, code, stderr)
		}
	}
}
