package clitests4

import (
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
)

// TestDOFRendersPNG renders a depth-of-field camera through every command that writes 8-bit PNG frames, which used to fail on a colour format mismatch.
func TestDOFRendersPNG(t *testing.T) {
	const dofScene = "testdata/dof.scene.yaml"
	for name, args := range map[string][]string{
		"render":      {"render", dofScene, "-size", clitest1.TinySize, "-o", filepath.Join(t.TempDir(), "r.png")},
		"render aces": {"render", dofScene, "-size", clitest1.TinySize, "-tonemap", "aces", "-o", filepath.Join(t.TempDir(), "r.png")},
		"frames":      {"frames", dofScene, "-anim", clitest1.SpinAnim, "-size", clitest1.TinySize, "-o", t.TempDir()},
		"turntable":   {"turntable", dofScene, "-frames", "2", "-size", clitest1.TinySize, "-o", t.TempDir()},
	} {
		t.Run(name, func(t *testing.T) {
			if code, _, stderr := clitest1.RunCapture(t, args...); code != clicore.ExitOK {
				t.Fatalf("exit %d, stderr=%s", code, stderr)
			}
		})
	}
}
