package clitest4

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
)

// renderJSON runs kiln render -json on the fixture with extra flags into a new file and returns the exit code and the document.
func RenderJSON(t *testing.T, extra ...string) (int, climesh.RenderResult) {
	t.Helper()
	out := filepath.Join(t.TempDir(), "r.png")
	args := append([]string{"render", clitest1.SpinScene, "-size", clitest1.TinySize, "-o", out, "-json"}, extra...)
	code, stdout, stderr := clitest1.RunCapture(t, args...)
	var doc climesh.RenderResult
	clitest1.DecodeOne(t, stdout, &doc)
	if code == clicore.ExitUsage {
		t.Fatalf("kiln %s: usage error; stderr:\n%s", strings.Join(args, " "), stderr)
	}
	return code, doc
}
