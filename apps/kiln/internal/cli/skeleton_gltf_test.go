package cli

import (
	"path/filepath"
	"testing"
)

// TestSkeletonOverlayGLTFSkinCLI renders a glTF-skinned model, whose skin is reached through its drawables rather than Built.Skins, and checks that -skeleton draws its bones.
func TestSkeletonOverlayGLTFSkinCLI(t *testing.T) {
	dir := t.TempDir()
	glbPath := filepath.Join(dir, "skinned.glb")
	if code, _, stderr := runCapture(t, "export", writeSkinnedPBRScene(t, dir), "-o", glbPath); code != ExitOK {
		t.Fatalf("export: exit %d, stderr=%s", code, stderr)
	}
	var plain, skel renderResult
	for _, tc := range []struct {
		flags []string
		dst   *renderResult
	}{
		{nil, &plain},
		{[]string{"-skeleton"}, &skel},
	} {
		args := append([]string{"render", glbPath, "-size", "48x36", "-device", "cpu", "-o", filepath.Join(dir, "r.png"), "-json"}, tc.flags...)
		code, stdout, stderr := runCapture(t, args...)
		if code != ExitOK {
			t.Fatalf("%v: exit %d, stderr=%s", args, code, stderr)
		}
		decodeOne(t, stdout, tc.dst)
	}
	if plain.PixelSHA256 == skel.PixelSHA256 {
		t.Error("-skeleton drew nothing over a glTF-skinned model")
	}
}
