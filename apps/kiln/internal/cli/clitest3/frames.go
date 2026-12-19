package clitest3

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediacore"
)

// renderFrames runs kiln frames on the fixture into a new directory with extra flags, requires exit 0, and returns the directory and its manifest.
func RenderFrames(t *testing.T, extra ...string) (string, mediacore.Manifest) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "out")
	args := append([]string{"frames", clitest1.SpinScene, "-anim", clitest1.SpinAnim, "-size", clitest1.TinySize, "-o", dir}, extra...)
	code, stdout, stderr := clitest1.RunCapture(t, args...)
	if code != clicore.ExitOK {
		t.Fatalf("kiln %s = exit %d; stderr:\n%s", strings.Join(args, " "), code, stderr)
	}
	if stdout != dir+"\n" {
		t.Errorf("stdout = %q, want the output directory", stdout)
	}
	m, err := mediacore.ReadManifest(filepath.Join(dir, mediacore.ManifestName))
	if err != nil {
		t.Fatal(err)
	}
	return dir, m
}
