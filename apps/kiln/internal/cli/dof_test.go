package cli

import (
	"path/filepath"
	"testing"
)

// TestDOFRendersPNG renders a depth-of-field camera through every command that writes 8-bit PNG frames, which used to fail on a colour format mismatch.
func TestDOFRendersPNG(t *testing.T) {
	const dofScene = "testdata/dof.scene.yaml"
	for name, args := range map[string][]string{
		"render":      {"render", dofScene, "-size", tinySize, "-o", filepath.Join(t.TempDir(), "r.png")},
		"render aces": {"render", dofScene, "-size", tinySize, "-tonemap", "aces", "-o", filepath.Join(t.TempDir(), "r.png")},
		"frames":      {"frames", dofScene, "-anim", spinAnim, "-size", tinySize, "-o", t.TempDir()},
		"turntable":   {"turntable", dofScene, "-frames", "2", "-size", tinySize, "-o", t.TempDir()},
	} {
		t.Run(name, func(t *testing.T) {
			if code, _, stderr := runCapture(t, args...); code != ExitOK {
				t.Fatalf("exit %d, stderr=%s", code, stderr)
			}
		})
	}
}
