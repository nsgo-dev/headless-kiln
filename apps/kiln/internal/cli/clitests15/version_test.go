package clitests15

import (
	"runtime"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
)

// TestVersion asks kiln for its version in each way one asks a program: all print the build the pipeline manifest records, and the platform.
func TestVersion(t *testing.T) {
	want := "kiln " + strings.ReplaceAll(authorglb.BuildVersion(), "|", " ") + " " + runtime.GOOS + "/" + runtime.GOARCH + "\n"
	for _, name := range []string{"version", "--version", "-version"} {
		if code, stdout, stderr := clitest1.RunCapture(t, name); code != clicore.ExitOK || stdout != want || stderr != "" {
			t.Errorf("kiln %s: exit %d, %q, stderr %q; want %q", name, code, stdout, stderr, want)
		}
	}
	code, stdout, _ := clitest1.RunCapture(t, "--version", "-json")
	var doc struct {
		Command, Kiln, Game, Go, Platform string
		OK                                bool
	}
	clitest1.DecodeOne(t, stdout, &doc)
	if code != clicore.ExitOK || !doc.OK || doc.Command != "version" || doc.Kiln != authorglb.BuildVersion() || doc.Game == "" || !strings.HasPrefix(doc.Go, "go") || doc.Platform != runtime.GOOS+"/"+runtime.GOARCH {
		t.Errorf("kiln --version -json: exit %d, %s", code, stdout)
	}
	if code, _, _ := clitest1.RunCapture(t, "version", "x"); code != clicore.ExitUsage {
		t.Errorf("kiln version x: exit %d, want %d", code, clicore.ExitUsage)
	}
}
