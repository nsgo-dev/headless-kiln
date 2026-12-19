package clitest4

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
)

// sculptIn runs kiln sculpt on body, written to dir/name.sculpt.yaml, with flags, and returns the result and the bytes written to out.
func SculptIn(t *testing.T, dir, name, body, out string, flags ...string) (clicore.SculptResult, []byte) {
	t.Helper()
	in := filepath.Join(dir, name+".sculpt.yaml")
	clitest2.WriteFile(t, in, body)
	code, st, stderr := clitest1.RunCapture(t, append([]string{"sculpt", in, "-o", out, "-json"}, flags...)...)
	if code != clicore.ExitOK {
		t.Fatalf("kiln sculpt %v: exit %d, stdout=%s stderr=%s", flags, code, st, stderr)
	}
	var sr clicore.SculptResult
	clitest1.DecodeOne(t, st, &sr)
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	return sr, data
}
