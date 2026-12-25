package clitests15

import (
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
)

// TestSnowOnTemplates lays snow on the scenes kiln init writes, whose props are CSG primitives, and checks the scenes kiln snow makes of them.
func TestSnowOnTemplates(t *testing.T) {
	for _, template := range []string{"scene", "character", "prop"} {
		t.Run(template, func(t *testing.T) {
			dir := t.TempDir()
			if code, _, stderr := clitest1.RunCapture(t, "init", "-template", template, dir); code != clicore.ExitOK {
				t.Fatalf("kiln init: exit %d: %s", code, stderr)
			}
			scenes, err := filepath.Glob(filepath.Join(dir, "*.scene.yaml"))
			if err != nil || len(scenes) == 0 {
				t.Fatalf("the template wrote no scene: %v", err)
			}
			for _, scene := range scenes {
				out := filepath.Join(dir, "snowed.scene.yaml")
				if code, _, stderr := clitest1.RunCapture(t, "snow", scene, "-o", out); code != clicore.ExitOK {
					t.Fatalf("kiln snow %s: exit %d: %s", filepath.Base(scene), code, stderr)
				}
				if code, stdout, stderr := clitest1.RunCapture(t, "check", out); code != clicore.ExitOK {
					t.Fatalf("kiln check of the snowed scene: exit %d: %s%s", code, stdout, stderr)
				}
			}
		})
	}
}
