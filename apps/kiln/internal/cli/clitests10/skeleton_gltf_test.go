package clitests10

import (
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest4"
)

// TestSkeletonOverlayGLTFSkinCLI renders a glTF-skinned model, whose skin is reached through its drawables rather than Built.Skins, and checks that -skeleton draws its bones.
func TestSkeletonOverlayGLTFSkinCLI(t *testing.T) {
	dir := t.TempDir()
	glbPath := filepath.Join(dir, "skinned.glb")
	if code, _, stderr := clitest1.RunCapture(t, "export", clitest4.WriteSkinnedPBRScene(t, dir), "-o", glbPath); code != clicore.ExitOK {
		t.Fatalf("export: exit %d, stderr=%s", code, stderr)
	}
	var plain, skel climesh.RenderResult
	for _, tc := range []struct {
		flags []string
		dst   *climesh.RenderResult
	}{
		{nil, &plain},
		{[]string{"-skeleton"}, &skel},
	} {
		args := append([]string{"render", glbPath, "-size", "48x36", "-device", "cpu", "-o", filepath.Join(dir, "r.png"), "-json"}, tc.flags...)
		code, stdout, stderr := clitest1.RunCapture(t, args...)
		if code != clicore.ExitOK {
			t.Fatalf("%v: exit %d, stderr=%s", args, code, stderr)
		}
		clitest1.DecodeOne(t, stdout, tc.dst)
	}
	if plain.PixelSHA256 == skel.PixelSHA256 {
		t.Error("-skeleton drew nothing over a glTF-skinned model")
	}
}
