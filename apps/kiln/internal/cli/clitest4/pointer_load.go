package clitest4

import (
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
)

// pointerTestGLB writes matanimTestGLB keyed by matanim into clip Idle: emissive strength 0 to 4, the Torch light's intensity 5 to 1 and the Cam camera's yfov 0.8 to 0.4 over the second.
func PointerTestGLB(t *testing.T, dir string) string {
	t.Helper()
	in, out := filepath.Join(dir, "rune.glb"), filepath.Join(dir, "lit.glb")
	clitest2.MatanimTestGLB(t, in)
	code, stdout, stderr := clitest1.RunCapture(t, "matanim", in, "-clip", "Idle", "-o", out,
		"-key", "material:Rune.emissiveStrength = 0:0; 1:4",
		"-key", "light:Torch.intensity = 0:5; 1:1",
		"-key", "camera:Cam.yfov = 0:0.8; 1:0.4")
	if code != clicore.ExitOK {
		t.Fatalf("matanim: %d %s %s", code, stdout, stderr)
	}
	return out
}
